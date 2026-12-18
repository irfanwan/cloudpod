# Deployment Templates (Allowlist)

Folder ini disiapkan untuk menyimpan definisi template container yang diizinkan (allowlist) pada **Tahap 7 — Container Deployment**.

Aturan keamanan:
- Tidak ada arbitrary Docker image dari input pengguna.
- Semua image harus memiliki tag versi eksplisit dan batas CPU, RAM, PID, serta port yang dikelola backend.
