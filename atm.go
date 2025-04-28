package main

import (
	"bufio"
	"database/sql"
	"fmt"
	"os"
	"strings"

	_ "github.com/go-sql-driver/mysql"
)

// Database connection information
const (
	DBUser     = "root"
	DBPassword = ""
	DBName     = "atm_db"
	DBHost     = "localhost"
	DBPort     = "3306"
)

// Global variables to keep track of login state
var (
	isLoggedIn  bool
	loggedInID  int
	loggedInName string
)

// Function to initialize database
func initDB() (*sql.DB, error) {
	connectionString := fmt.Sprintf("%s:%s@tcp(%s:%s)/%s", DBUser, DBPassword, DBHost, DBPort, DBName)
	db, err := sql.Open("mysql", connectionString)
	if err != nil {
		return nil, err
	}

	// Create tables if they don't exist
	createAccountsTable := `CREATE TABLE IF NOT EXISTS accounts (
		id INT AUTO_INCREMENT PRIMARY KEY,
		name VARCHAR(100) NOT NULL,
		pin VARCHAR(6) NOT NULL,
		balance DECIMAL(15,2) DEFAULT 0.00,
		created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
	);`

	_, err = db.Exec(createAccountsTable)
	if err != nil {
		return nil, err
	}

	createTransactionsTable := `CREATE TABLE IF NOT EXISTS transactions (
		id INT AUTO_INCREMENT PRIMARY KEY,
		account_id INT NOT NULL,
		type ENUM('deposit', 'withdraw', 'transfer_in', 'transfer_out') NOT NULL,
		amount DECIMAL(15,2) NOT NULL,
		target_id INT NULL,
		created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
		FOREIGN KEY (account_id) REFERENCES accounts(id)
	);`

	_, err = db.Exec(createTransactionsTable)
	if err != nil {
		return nil, err
	}

	return db, nil
}

// Function to register new account
func register(db *sql.DB, name, pin string) error {
	// Insert new account
	_, err := db.Exec("INSERT INTO accounts (name, pin) VALUES (?, ?)", name, pin)
	return err
}

// Function to login
func login(db *sql.DB, id int, pin string) (bool, string, error) {
	var storedPin string
	var name string
	
	err := db.QueryRow("SELECT pin, name FROM accounts WHERE id = ?", id).Scan(&storedPin, &name)
	if err != nil {
		if err == sql.ErrNoRows {
			return false, "", fmt.Errorf("akun dengan ID %d tidak ditemukan", id)
		}
		return false, "", err
	}

	// Check if PIN matches
	if storedPin == pin {
		return true, name, nil
	}
	
	return false, "", fmt.Errorf("PIN tidak valid")
}

// Function to check balance
func checkBalance(db *sql.DB, accountID int) (float64, error) {
	// Validation: User must be logged in
	if !isLoggedIn {
		return 0, fmt.Errorf("silakan login terlebih dahulu")
	}
	
	var balance float64
	err := db.QueryRow("SELECT balance FROM accounts WHERE id = ?", accountID).Scan(&balance)
	if err != nil {
		return 0, err
	}
	
	return balance, nil
}

// Function to deposit money
func deposit(db *sql.DB, accountID int, amount float64) error {
	// Validation: User must be logged in
	if !isLoggedIn {
		return fmt.Errorf("silakan login terlebih dahulu")
	}
	
	// Start transaction
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	
	// Update balance
	_, err = tx.Exec("UPDATE accounts SET balance = balance + ? WHERE id = ?", amount, accountID)
	if err != nil {
		tx.Rollback()
		return err
	}
	
	// Record transaction
	_, err = tx.Exec("INSERT INTO transactions (account_id, type, amount) VALUES (?, 'deposit', ?)", 
		accountID, amount)
	if err != nil {
		tx.Rollback()
		return err
	}
	
	// Commit transaction
	return tx.Commit()
}

// Function to withdraw money
func withdraw(db *sql.DB, accountID int, amount float64) error {
	// Validation: User must be logged in
	if !isLoggedIn {
		return fmt.Errorf("silakan login terlebih dahulu")
	}
	
	// Check balance first
	var balance float64
	err := db.QueryRow("SELECT balance FROM accounts WHERE id = ?", accountID).Scan(&balance)
	if err != nil {
		return err
	}
	
	// Validate balance is sufficient
	if balance < amount {
		return fmt.Errorf("saldo tidak mencukupi")
	}
	
	// Start transaction
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	
	// Update balance
	_, err = tx.Exec("UPDATE accounts SET balance = balance - ? WHERE id = ?", amount, accountID)
	if err != nil {
		tx.Rollback()
		return err
	}
	
	// Record transaction
	_, err = tx.Exec("INSERT INTO transactions (account_id, type, amount) VALUES (?, 'withdraw', ?)", 
		accountID, amount)
	if err != nil {
		tx.Rollback()
		return err
	}
	
	// Commit transaction
	return tx.Commit()
}

// Function to transfer money
func transfer(db *sql.DB, fromID int, toID int, amount float64) error {
	// Validation: User must be logged in
	if !isLoggedIn {
		return fmt.Errorf("silakan login terlebih dahulu")
	}
	
	// Check if target account exists
	var targetExists bool
	err := db.QueryRow("SELECT EXISTS(SELECT 1 FROM accounts WHERE id = ?)", toID).Scan(&targetExists)
	if err != nil {
		return err
	}
	
	if !targetExists {
		return fmt.Errorf("akun tujuan dengan ID %d tidak ditemukan", toID)
	}
	
	// Check balance first
	var balance float64
	err = db.QueryRow("SELECT balance FROM accounts WHERE id = ?", fromID).Scan(&balance)
	if err != nil {
		return err
	}
	
	// Validate balance is sufficient
	if balance < amount {
		return fmt.Errorf("saldo tidak mencukupi")
	}
	
	// Start transaction
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	
	// Decrease sender's balance
	_, err = tx.Exec("UPDATE accounts SET balance = balance - ? WHERE id = ?", amount, fromID)
	if err != nil {
		tx.Rollback()
		return err
	}
	
	// Increase recipient's balance
	_, err = tx.Exec("UPDATE accounts SET balance = balance + ? WHERE id = ?", amount, toID)
	if err != nil {
		tx.Rollback()
		return err
	}
	
	// Record transfer_out transaction
	_, err = tx.Exec("INSERT INTO transactions (account_id, type, amount, target_id) VALUES (?, 'transfer_out', ?, ?)", 
		fromID, amount, toID)
	if err != nil {
		tx.Rollback()
		return err
	}
	
	// Record transfer_in transaction
	_, err = tx.Exec("INSERT INTO transactions (account_id, type, amount, target_id) VALUES (?, 'transfer_in', ?, ?)", 
		toID, amount, fromID)
	if err != nil {
		tx.Rollback()
		return err
	}
	
	// Commit transaction
	return tx.Commit()
}

// Function to get transaction history
func getTransactionHistory(db *sql.DB, accountID int) ([]string, error) {
	// Validation: User must be logged in
	if !isLoggedIn {
		return nil, fmt.Errorf("silakan login terlebih dahulu")
	}
	
	rows, err := db.Query(`
		SELECT t.id, t.type, t.amount, t.created_at, 
		       CASE WHEN t.target_id IS NOT NULL THEN a.name ELSE NULL END AS target_name
		FROM transactions t
		LEFT JOIN accounts a ON t.target_id = a.id
		WHERE t.account_id = ?
		ORDER BY t.created_at DESC
	`, accountID)
	
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	
	var history []string
	
	for rows.Next() {
		var id int
		var transType string
		var amount float64
		var createdAt string
		var targetName sql.NullString
		
		err := rows.Scan(&id, &transType, &amount, &createdAt, &targetName)
		if err != nil {
			return nil, err
		}
		
		var entry string
		switch transType {
		case "deposit":
			entry = fmt.Sprintf("[%s] Deposit: +Rp%.2f", createdAt, amount)
		case "withdraw":
			entry = fmt.Sprintf("[%s] Withdraw: -Rp%.2f", createdAt, amount)
		case "transfer_out":
			targetNameStr := "Unknown"
			if targetName.Valid {
				targetNameStr = targetName.String
			}
			entry = fmt.Sprintf("[%s] Transfer keluar ke %s: -Rp%.2f", createdAt, targetNameStr, amount)
		case "transfer_in":
			senderNameStr := "Unknown"
			if targetName.Valid {
				senderNameStr = targetName.String
			}
			entry = fmt.Sprintf("[%s] Transfer masuk dari %s: +Rp%.2f", createdAt, senderNameStr, amount)
		}
		
		history = append(history, entry)
	}
	
	return history, nil
}

func main() {
	fmt.Println("==== APLIKASI SIMULASI ATM ====")
	
	// Connect to database
	db, err := initDB()
	if err != nil {
		fmt.Println("Error connecting to database:", err)
		return
	}
	defer db.Close()
	
	reader := bufio.NewReader(os.Stdin)
	
	for {
		// Display menu
		fmt.Println("\nMenu:")
		fmt.Println("1. Register")
		
		if isLoggedIn {
			fmt.Printf("2. Logout (Logged in as %s - ID: %d)\n", loggedInName, loggedInID)
			fmt.Println("3. Check Balance")
			fmt.Println("4. Deposit")
			fmt.Println("5. Withdraw")
			fmt.Println("6. Transfer")
			fmt.Println("7. Transaction History")
		} else {
			fmt.Println("2. Login")
		}
		
		fmt.Println("0. Exit")
		
		fmt.Print("\nPilih menu: ")
		menuInput, _ := reader.ReadString('\n')
		menuInput = strings.TrimSpace(menuInput)
		
		switch menuInput {
		case "0":
			fmt.Println("Terima kasih telah menggunakan Aplikasi ATM.")
			return
			
		case "1": // Register
			fmt.Print("Masukkan nama: ")
			name, _ := reader.ReadString('\n')
			name = strings.TrimSpace(name)
			
			fmt.Print("Masukkan PIN (6 digit): ")
			pin, _ := reader.ReadString('\n')
			pin = strings.TrimSpace(pin)
			
			if len(pin) != 6 {
				fmt.Println("PIN harus 6 digit.")
				continue
			}
			
			err := register(db, name, pin)
			if err != nil {
				fmt.Println("Error registrasi:", err)
				continue
			}
			
			// Get the newly created account ID
			var newID int
			err = db.QueryRow("SELECT LAST_INSERT_ID()").Scan(&newID)
			if err != nil {
				fmt.Println("Error mendapatkan ID:", err)
				continue
			}
			
			fmt.Printf("Registrasi berhasil! ID Anda adalah: %d\n", newID)
			
		case "2": // Login or Logout
			if isLoggedIn {
				// Logout
				isLoggedIn = false
				loggedInID = 0
				loggedInName = ""
				fmt.Println("Logout berhasil.")
			} else {
				// Login
				fmt.Print("Masukkan ID: ")
				var idInput string
				idInput, _ = reader.ReadString('\n')
				idInput = strings.TrimSpace(idInput)
				
				var id int
				_, err := fmt.Sscanf(idInput, "%d", &id)
				if err != nil {
					fmt.Println("ID harus berupa angka.")
					continue
				}
				
				fmt.Print("Masukkan PIN: ")
				pin, _ := reader.ReadString('\n')
				pin = strings.TrimSpace(pin)
				
				success, name, err := login(db, id, pin)
				if err != nil {
					fmt.Println("Error login:", err)
					continue
				}
				
				if success {
					isLoggedIn = true
					loggedInID = id
					loggedInName = name
					fmt.Printf("Login berhasil! Selamat datang, %s.\n", name)
				} else {
					fmt.Println("Login gagal. Cek kembali ID dan PIN Anda.")
				}
			}
			
		case "3": // Check Balance
			if !isLoggedIn {
				fmt.Println("Silakan login terlebih dahulu.")
				continue
			}
			
			balance, err := checkBalance(db, loggedInID)
			if err != nil {
				fmt.Println("Error:", err)
				continue
			}
			
			fmt.Printf("Saldo Anda: Rp%.2f\n", balance)
			
		case "4": // Deposit
			if !isLoggedIn {
				fmt.Println("Silakan login terlebih dahulu.")
				continue
			}
			
			fmt.Print("Masukkan jumlah deposit: ")
			var amountInput string
			amountInput, _ = reader.ReadString('\n')
			amountInput = strings.TrimSpace(amountInput)
			
			var amount float64
			_, err := fmt.Sscanf(amountInput, "%f", &amount)
			if err != nil {
				fmt.Println("Jumlah harus berupa angka.")
				continue
			}
			
			if amount <= 0 {
				fmt.Println("Jumlah deposit harus lebih dari 0.")
				continue
			}
			
			err = deposit(db, loggedInID, amount)
			if err != nil {
				fmt.Println("Error deposit:", err)
				continue
			}
			
			fmt.Printf("Deposit Rp%.2f berhasil.\n", amount)
			
		case "5": // Withdraw
			if !isLoggedIn {
				fmt.Println("Silakan login terlebih dahulu.")
				continue
			}
			
			fmt.Print("Masukkan jumlah penarikan: ")
			var amountInput string
			amountInput, _ = reader.ReadString('\n')
			amountInput = strings.TrimSpace(amountInput)
			
			var amount float64
			_, err := fmt.Sscanf(amountInput, "%f", &amount)
			if err != nil {
				fmt.Println("Jumlah harus berupa angka.")
				continue
			}
			
			if amount <= 0 {
				fmt.Println("Jumlah penarikan harus lebih dari 0.")
				continue
			}
			
			err = withdraw(db, loggedInID, amount)
			if err != nil {
				fmt.Println("Error penarikan:", err)
				continue
			}
			
			fmt.Printf("Penarikan Rp%.2f berhasil.\n", amount)
			
		case "6": // Transfer
			if !isLoggedIn {
				fmt.Println("Silakan login terlebih dahulu.")
				continue
			}
			
			fmt.Print("Masukkan ID akun tujuan: ")
			var toIDInput string
			toIDInput, _ = reader.ReadString('\n')
			toIDInput = strings.TrimSpace(toIDInput)
			
			var toID int
			_, err := fmt.Sscanf(toIDInput, "%d", &toID)
			if err != nil {
				fmt.Println("ID harus berupa angka.")
				continue
			}
			
			if toID == loggedInID {
				fmt.Println("Tidak dapat transfer ke akun sendiri.")
				continue
			}
			
			fmt.Print("Masukkan jumlah transfer: ")
			var amountInput string
			amountInput, _ = reader.ReadString('\n')
			amountInput = strings.TrimSpace(amountInput)
			
			var amount float64
			_, err = fmt.Sscanf(amountInput, "%f", &amount)
			if err != nil {
				fmt.Println("Jumlah harus berupa angka.")
				continue
			}
			
			if amount <= 0 {
				fmt.Println("Jumlah transfer harus lebih dari 0.")
				continue
			}
			
			err = transfer(db, loggedInID, toID, amount)
			if err != nil {
				fmt.Println("Error transfer:", err)
				continue
			}
			
			fmt.Printf("Transfer Rp%.2f ke akun ID: %d berhasil.\n", amount, toID)
			
		case "7": // Transaction History
			if !isLoggedIn {
				fmt.Println("Silakan login terlebih dahulu.")
				continue
			}
			
			history, err := getTransactionHistory(db, loggedInID)
			if err != nil {
				fmt.Println("Error mendapatkan riwayat transaksi:", err)
				continue
			}
			
			if len(history) == 0 {
				fmt.Println("Belum ada riwayat transaksi.")
				continue
			}
			
			fmt.Println("\n==== RIWAYAT TRANSAKSI ====")
			for _, entry := range history {
				fmt.Println(entry)
			}
			
		default:
			fmt.Println("Menu tidak valid.")
		}
	}
}