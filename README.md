# 💳 ATM Simulation CLI App (Golang + MySQL)

Aplikasi Command Line Interface (CLI) untuk simulasi mesin ATM menggunakan bahasa Go dan MySQL.

## ✅ Fitur

- Register akun baru
- Login dan logout
- Cek saldo
- Deposit (Setor tunai)
- Withdraw (Tarik tunai)
- Transfer antar akun
- Riwayat transaksi

## 🧱 Struktur Database

**Database:** `atm_db`

### Tabel: `accounts`

| Kolom      | Tipe          | Deskripsi                 |
|------------|---------------|---------------------------|
| id         | INT           | Primary Key, Auto Increment |
| name       | VARCHAR(100)  | Nama pengguna             |
| pin        | VARCHAR(6)    | PIN 6 digit               |
| balance    | DECIMAL(15,2) | Saldo akun                |
| created_at | TIMESTAMP     | Waktu pembuatan akun      |

### Tabel: `transactions`

| Kolom      | Tipe          | Deskripsi                            |
|------------|---------------|--------------------------------------|
| id         | INT           | Primary Key, Auto Increment          |
| account_id | INT           | Foreign Key ke tabel `accounts`      |
| type       | ENUM          | deposit, withdraw, transfer_in, transfer_out |
| amount     | DECIMAL(15,2) | Jumlah transaksi                     |
| target_id  | INT (nullable)| ID tujuan jika transfer              |
| created_at | TIMESTAMP     | Waktu transaksi                      |
