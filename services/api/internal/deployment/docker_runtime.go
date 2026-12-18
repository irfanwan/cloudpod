package deployment

import (
	"context"
	"fmt"
	"io"
	"strconv"
	"time"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/image"
	"github.com/docker/docker/client"
	"github.com/docker/go-connections/nat"
)

const defaultContainerPidsLimit int64 = 256

// DockerRuntime interacts with the local Docker Engine via the official Docker Go SDK
// (never via shell command interpolation).
type DockerRuntime struct {
	cli *client.Client
}

func NewDockerRuntime() (*DockerRuntime, error) {
	cli, err := client.NewClientWithOpts(client.FromEnv, client.WithAPIVersionNegotiation())
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrRuntimeUnavailable, err)
	}
	return &DockerRuntime{cli: cli}, nil
}

func (d *DockerRuntime) Close() error {
	if d.cli == nil {
		return nil
	}
	return d.cli.Close()
}

func (d *DockerRuntime) ensureImage(ctx context.Context, imageRef string) error {
	_, _, err := d.cli.ImageInspectWithRaw(ctx, imageRef)
	if err == nil {
		return nil
	}
	if !client.IsErrNotFound(err) {
		return fmt.Errorf("inspect image %s: %w", imageRef, err)
	}

	pullCtx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()

	reader, err := d.cli.ImagePull(pullCtx, imageRef, image.PullOptions{})
	if err != nil {
		return fmt.Errorf("pull image %s: %w", imageRef, err)
	}
	defer reader.Close()

	_, _ = io.Copy(io.Discard, reader)
	return nil
}

func (d *DockerRuntime) CreateAndStart(ctx context.Context, spec RuntimeCreateSpec) (RuntimeInfo, error) {
	if err := d.ensureImage(ctx, spec.Image); err != nil {
		return RuntimeInfo{}, fmt.Errorf("%w: %v", ErrRuntimeFailed, err)
	}

	portSpec := nat.Port(fmt.Sprintf("%d/tcp", spec.InternalPort))
	exposedPorts := nat.PortSet{portSpec: struct{}{}}
	portBindings := nat.PortMap{
		portSpec: []nat.PortBinding{
			{
				// Bind strictly to localhost; Docker allocates a free ephemeral host port.
				HostIP:   "127.0.0.1",
				HostPort: "",
			},
		},
	}

	pidsLimit := defaultContainerPidsLimit
	nanoCPUs := int64(spec.CPULimit * 1e9)
	if nanoCPUs <= 0 {
		nanoCPUs = 250_000_000 // 0.25 CPU fallback
	}
	memoryBytes := int64(spec.MemoryLimitMB) * 1024 * 1024
	if memoryBytes <= 0 {
		memoryBytes = 64 * 1024 * 1024
	}

	var capAdd []string
	if spec.InternalPort > 0 && spec.InternalPort < 1024 {
		capAdd = []string{"NET_BIND_SERVICE"}
	}

	containerName := "clouddeck-" + spec.DeploymentID.String()[:12]

	created, err := d.cli.ContainerCreate(
		ctx,
		&container.Config{
			Image:        spec.Image,
			Env:          spec.Env,
			ExposedPorts: exposedPorts,
			Labels: map[string]string{
				"clouddeck.managed":       "true",
				"clouddeck.deployment_id": spec.DeploymentID.String(),
				"clouddeck.user_id":       spec.UserID.String(),
			},
		},
		&container.HostConfig{
			PortBindings: portBindings,
			Privileged:   false,
			CapDrop:      []string{"ALL"},
			CapAdd:       capAdd,
			SecurityOpt:  []string{"no-new-privileges:true"},
			Resources: container.Resources{
				NanoCPUs:  nanoCPUs,
				Memory:    memoryBytes,
				PidsLimit: &pidsLimit,
			},
		},
		nil,
		nil,
		containerName,
	)
	if err != nil {
		return RuntimeInfo{}, fmt.Errorf("%w: create container: %v", ErrRuntimeFailed, err)
	}

	if err := d.cli.ContainerStart(ctx, created.ID, container.StartOptions{}); err != nil {
		_ = d.cli.ContainerRemove(ctx, created.ID, container.RemoveOptions{Force: true})
		return RuntimeInfo{}, fmt.Errorf("%w: start container: %v", ErrRuntimeFailed, err)
	}

	info, err := d.Inspect(ctx, created.ID, spec.InternalPort)
	if err != nil {
		return RuntimeInfo{
			RuntimeID: created.ID,
			Status:    StatusRunning,
		}, nil
	}
	return info, nil
}

func (d *DockerRuntime) Inspect(ctx context.Context, runtimeID string, internalPort int) (RuntimeInfo, error) {
	inspectCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	inspected, err := d.cli.ContainerInspect(inspectCtx, runtimeID)
	if err != nil {
		if client.IsErrNotFound(err) {
			return RuntimeInfo{RuntimeID: runtimeID, Status: StatusStopped}, nil
		}
		return RuntimeInfo{}, fmt.Errorf("%w: inspect container: %v", ErrRuntimeFailed, err)
	}

	status := StatusStopped
	if inspected.State != nil {
		switch {
		case inspected.State.Running:
			status = StatusRunning
		case inspected.State.ExitCode != 0:
			status = StatusFailed
		default:
			status = StatusStopped
		}
	}

	var publicPort int
	if inspected.NetworkSettings != nil && internalPort > 0 {
		portKey := nat.Port(fmt.Sprintf("%d/tcp", internalPort))
		if bindings, ok := inspected.NetworkSettings.Ports[portKey]; ok && len(bindings) > 0 {
			if p, parseErr := strconv.Atoi(bindings[0].HostPort); parseErr == nil {
				publicPort = p
			}
		}
	}

	return RuntimeInfo{
		RuntimeID:  runtimeID,
		Status:     status,
		PublicPort: publicPort,
	}, nil
}

func (d *DockerRuntime) Start(ctx context.Context, runtimeID string, internalPort int) (RuntimeInfo, error) {
	startCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	if err := d.cli.ContainerStart(startCtx, runtimeID, container.StartOptions{}); err != nil {
		return RuntimeInfo{}, fmt.Errorf("%w: start container: %v", ErrRuntimeFailed, err)
	}
	info, err := d.Inspect(ctx, runtimeID, internalPort)
	if err != nil {
		return RuntimeInfo{
			RuntimeID: runtimeID,
			Status:    StatusRunning,
		}, nil
	}
	return info, nil
}

func (d *DockerRuntime) Stop(ctx context.Context, runtimeID string) error {
	stopCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	timeoutSec := 5
	if err := d.cli.ContainerStop(stopCtx, runtimeID, container.StopOptions{Timeout: &timeoutSec}); err != nil && !client.IsErrNotFound(err) {
		return fmt.Errorf("%w: stop container: %v", ErrRuntimeFailed, err)
	}
	return nil
}

func (d *DockerRuntime) StopAndRemove(ctx context.Context, runtimeID string) error {
	stopCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	timeoutSec := 5
	if err := d.cli.ContainerStop(stopCtx, runtimeID, container.StopOptions{Timeout: &timeoutSec}); err != nil && !client.IsErrNotFound(err) {
		return fmt.Errorf("%w: stop container: %v", ErrRuntimeFailed, err)
	}
	if err := d.cli.ContainerRemove(stopCtx, runtimeID, container.RemoveOptions{Force: true}); err != nil && !client.IsErrNotFound(err) {
		return fmt.Errorf("%w: remove container: %v", ErrRuntimeFailed, err)
	}
	return nil
}
