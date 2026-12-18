package auth

import (
	"context"
	"fmt"
	"html"
	"log/slog"
	"net/smtp"
	"strings"
)

// Mailer delivers verification codes and admin registration alerts.
type Mailer interface {
	DeliveryMode() string
	SendOTP(ctx context.Context, toEmail, code string) error
	SendNewUserAlert(ctx context.Context, adminEmail, userName, userEmail, method string) error
}

// SMTPMailer sends real verification emails using standard SMTP (e.g. Gmail App Password, Resend SMTP, Brevo).
type SMTPMailer struct {
	host string
	port string
	user string
	pass string
	from string
}

func NewSMTPMailer(host, port, user, pass, from string) *SMTPMailer {
	cleanFrom := strings.TrimSpace(from)
	if cleanFrom == "" {
		cleanFrom = strings.TrimSpace(user)
	}
	return &SMTPMailer{
		host: strings.TrimSpace(host),
		port: strings.TrimSpace(port),
		user: strings.TrimSpace(user),
		pass: pass,
		from: cleanFrom,
	}
}

func (m *SMTPMailer) DeliveryMode() string {
	return "email"
}

func (m *SMTPMailer) SendOTP(_ context.Context, toEmail, code string) error {
	addr := fmt.Sprintf("%s:%s", m.host, m.port)
	var auth smtp.Auth
	if m.user != "" && m.pass != "" {
		auth = smtp.PlainAuth("", m.user, m.pass, m.host)
	}

	subject := "Your CloudPod Verification Code"
	fromHeader := fmt.Sprintf("CloudPod <%s>", m.from)
	htmlBody := fmt.Sprintf(`<!doctype html>
<html>
<body style="margin:0;padding:24px;background-color:#f8fafc;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',Roboto,sans-serif;color:#0f172a;">
  <div style="max-width:460px;margin:0 auto;background:#ffffff;border:1px solid #e2e8f0;border-radius:12px;padding:32px;">
    <div style="font-size:18px;font-weight:600;color:#2563eb;margin-bottom:16px;">CloudPod</div>
    <h1 style="font-size:20px;font-weight:600;margin:0 0 8px 0;color:#0f172a;">Verify your email address</h1>
    <p style="font-size:14px;line-height:1.5;color:#475569;margin:0 0 24px 0;">
      Enter the verification code below to continue to your CloudPod workspace.
    </p>
    <div style="background:#eff6ff;border:1px solid #bfdbfe;border-radius:10px;padding:18px;text-align:center;margin-bottom:24px;">
      <span style="font-family:ui-monospace,SFMono-Regular,Menlo,monospace;font-size:32px;font-weight:700;letter-spacing:8px;color:#1d4ed8;">%s</span>
    </div>
    <p style="font-size:12px;line-height:1.5;color:#64748b;margin:0;">
      This code expires in 10 minutes. If you did not request this email, you can safely ignore it.
    </p>
  </div>
</body>
</html>`, code)

	msg := fmt.Sprintf(
		"From: %s\r\nTo: %s\r\nSubject: %s\r\nMIME-Version: 1.0\r\nContent-Type: text/html; charset=UTF-8\r\n\r\n%s",
		fromHeader, toEmail, subject, htmlBody,
	)

	if err := smtp.SendMail(addr, auth, m.from, []string{toEmail}, []byte(msg)); err != nil {
		return fmt.Errorf("smtp send otp: %w", err)
	}
	return nil
}

func (m *SMTPMailer) SendNewUserAlert(_ context.Context, adminEmail, userName, userEmail, method string) error {
	if strings.TrimSpace(adminEmail) == "" {
		return nil
	}
	addr := fmt.Sprintf("%s:%s", m.host, m.port)
	var auth smtp.Auth
	if m.user != "" && m.pass != "" {
		auth = smtp.PlainAuth("", m.user, m.pass, m.host)
	}

	subject := fmt.Sprintf("[CloudPod] New User Registered: %s", userName)
	fromHeader := fmt.Sprintf("CloudPod <%s>", m.from)
	htmlBody := fmt.Sprintf(`<!doctype html>
<html>
<body style="margin:0;padding:24px;background-color:#f8fafc;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',Roboto,sans-serif;color:#0f172a;">
  <div style="max-width:460px;margin:0 auto;background:#ffffff;border:1px solid #e2e8f0;border-radius:12px;padding:28px;">
    <div style="font-size:18px;font-weight:600;color:#2563eb;margin-bottom:14px;">CloudPod Admin</div>
    <h1 style="font-size:18px;font-weight:600;margin:0 0 8px 0;color:#0f172a;">New User Registered</h1>
    <p style="font-size:13px;line-height:1.5;color:#475569;margin:0 0 20px 0;">
      A new account has just joined your CloudPod workspace.
    </p>
    <table style="width:100%%;border-collapse:collapse;font-size:13px;">
      <tr>
        <td style="padding:8px 0;color:#64748b;border-bottom:1px solid #f1f5f9;">Name</td>
        <td style="padding:8px 0;font-weight:600;text-align:right;border-bottom:1px solid #f1f5f9;">%s</td>
      </tr>
      <tr>
        <td style="padding:8px 0;color:#64748b;border-bottom:1px solid #f1f5f9;">Email</td>
        <td style="padding:8px 0;font-weight:600;text-align:right;border-bottom:1px solid #f1f5f9;">%s</td>
      </tr>
      <tr>
        <td style="padding:8px 0;color:#64748b;">Sign-Up Method</td>
        <td style="padding:8px 0;font-weight:600;color:#2563eb;text-align:right;">%s</td>
      </tr>
    </table>
  </div>
</body>
</html>`, html.EscapeString(userName), html.EscapeString(userEmail), html.EscapeString(method))

	msg := fmt.Sprintf(
		"From: %s\r\nTo: %s\r\nSubject: %s\r\nMIME-Version: 1.0\r\nContent-Type: text/html; charset=UTF-8\r\n\r\n%s",
		fromHeader, adminEmail, subject, htmlBody,
	)

	if err := smtp.SendMail(addr, auth, m.from, []string{adminEmail}, []byte(msg)); err != nil {
		return fmt.Errorf("smtp send new user alert: %w", err)
	}
	return nil
}

// DevLogMailer prints the OTP code to the local backend log when SMTP is not configured.
// Never returns the OTP in the HTTP response body.
type DevLogMailer struct {
	logger *slog.Logger
}

func NewDevLogMailer(logger *slog.Logger) *DevLogMailer {
	return &DevLogMailer{logger: logger}
}

func (m *DevLogMailer) DeliveryMode() string {
	return "dev_log"
}

func (m *DevLogMailer) SendOTP(_ context.Context, toEmail, code string) error {
	if m.logger != nil {
		m.logger.Info("dev_email_otp_issued",
			"email", toEmail,
			"otp_code", code,
			"note", "Configure SMTP_HOST in .env to deliver real emails",
		)
	}
	return nil
}

func (m *DevLogMailer) SendNewUserAlert(_ context.Context, adminEmail, userName, userEmail, method string) error {
	if m.logger != nil {
		m.logger.Info("dev_admin_new_user_alert",
			"admin_email", adminEmail,
			"user_name", userName,
			"user_email", userEmail,
			"method", method,
		)
	}
	return nil
}
