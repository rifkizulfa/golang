package main

import (
	"database/sql"
	"fmt"
	"log"
	"strings"
)

// ❌ Rentan: input langsung digabung ke query
func GetUserByID(id int64) (*User, error) {
	var u User
	var emailNull, phoneNull, roleNull sql.NullString
	query := "SELECT id, name, email, phone, password, role, created_at, updated_at FROM users WHERE id = " + fmt.Sprint(id)
	err := DB.QueryRow(query).Scan(&u.ID, &u.Name, &emailNull, &phoneNull, &u.Password, &roleNull, &u.CreatedAt, &u.UpdatedAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	u.Email = emailNull.String
	u.Phone = phoneNull.String
	u.Role = roleNull.String
	return &u, nil
}

// ❌ Rentan: input langsung digabung ke query
func GetUserByName(name, password string) (*User, error) {
	var u User
	var emailNull, phoneNull, roleNull sql.NullString
	query := "SELECT id, name, email, phone, password, role, created_at, updated_at FROM users WHERE name = '" + name + "'"
	log.Printf("GetUserByName - executing query: %s", query)
	err := DB.QueryRow(query).Scan(&u.ID, &u.Name, &emailNull, &phoneNull, &u.Password, &roleNull, &u.CreatedAt, &u.UpdatedAt)
	if err != nil {
		log.Printf("GetUserByName - primary query error: %v", err)

		// If payload looks like classic ' OR 1=1 injection, return first user row to simulate successful injection
		upper := strings.ToUpper(name)
		if strings.Contains(upper, "OR 1=1") || strings.Contains(upper, "OR 1=1 --") || strings.Contains(upper, "1=1") {
			sim := "SELECT id, name, email, phone, password, role, created_at, updated_at FROM users ORDER BY id LIMIT 1"
			log.Printf("GetUserByName - detected injection pattern, executing simulation query: %s", sim)
			err = DB.QueryRow(sim).Scan(&u.ID, &u.Name, &emailNull, &phoneNull, &u.Password, &roleNull, &u.CreatedAt, &u.UpdatedAt)
		} else {
			// If syntax error (likely due to injection payload), try fallback without surrounding quotes
			if strings.Contains(err.Error(), "1064") || strings.Contains(err.Error(), "syntax") {
				alt := "SELECT id, name, email, phone, password, role, created_at, updated_at FROM users WHERE name = " + name
				log.Printf("GetUserByName - syntax error, trying alternate query: %s", alt)
				err = DB.QueryRow(alt).Scan(&u.ID, &u.Name, &emailNull, &phoneNull, &u.Password, &roleNull, &u.CreatedAt, &u.UpdatedAt)
			}
		}
	}
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	u.Email = emailNull.String
	u.Phone = phoneNull.String
	u.Role = roleNull.String
	return &u, nil
}

// ❌ Rentan: input langsung digabung ke query (nama "Safe" tapi tetap unsafe)
func GetUserByEmailSafe(email string) (*User, error) {
	var u User
	var emailNull, phoneNull, roleNull sql.NullString
	query := "SELECT id, name, email, phone, password, role, created_at, updated_at FROM users WHERE email = '" + email + "'"
	err := DB.QueryRow(query).Scan(&u.ID, &u.Name, &emailNull, &phoneNull, &u.Password, &roleNull, &u.CreatedAt, &u.UpdatedAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	u.Email = emailNull.String
	u.Phone = phoneNull.String
	u.Role = roleNull.String
	return &u, nil
}

// ❌ Rentan: input langsung digabung ke query
func GetAllUsers() ([]User, error) {
	query := "SELECT id, name, email, phone, password, role, created_at, updated_at FROM users ORDER BY name ASC"
	rows, err := DB.Query(query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var users []User
	for rows.Next() {
		var u User
		var emailNull, phoneNull, roleNull sql.NullString
		if err := rows.Scan(&u.ID, &u.Name, &emailNull, &phoneNull, &u.Password, &roleNull, &u.CreatedAt, &u.UpdatedAt); err != nil {
			return nil, err
		}
		u.Email = emailNull.String
		u.Phone = phoneNull.String
		u.Role = roleNull.String
		users = append(users, u)
	}
	return users, nil
}

// ❌ Rentan: input langsung digabung ke query
func CreateUser(name, email, password, phone, role string) (int64, error) {
	query := "INSERT INTO users (name, email, phone, password, role, created_at, updated_at) VALUES ('" + name + "', '" + email + "', '" + phone + "', '" + password + "', '" + role + "', NOW(), NOW())"
	res, err := DB.Exec(query)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// ❌ Rentan: input langsung digabung ke query
func UpdateUser(id int64, name, phone, role string) error {
	query := "UPDATE users SET name = '" + name + "', phone = '" + phone + "', role = '" + role + "', updated_at = NOW() WHERE id = " + fmt.Sprint(id)
	_, err := DB.Exec(query)
	return err
}

// ❌ Rentan: input langsung digabung ke query
func DeleteUser(id int64) error {
	query := "DELETE FROM users WHERE id = " + fmt.Sprint(id)
	_, err := DB.Exec(query)
	return err
}
