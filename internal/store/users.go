package store

import "time"

type User struct {
	ID      int64
	Name    string
	Phone   string
	IsOwner bool
}

func (s *Store) ListUsers() ([]User, error) {
	rows, err := s.db.Query(`SELECT id,name,phone,is_owner FROM users ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []User
	for rows.Next() {
		var u User
		if err := rows.Scan(&u.ID, &u.Name, &u.Phone, &u.IsOwner); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

func (s *Store) SaveUser(u *User) error {
	p, err := NormalizePhone(u.Phone)
	if err != nil {
		return err
	}
	u.Phone = p
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if u.ID == 0 {
		r, err := tx.Exec(`INSERT INTO users(name,phone,is_owner,created_at) VALUES(?,?,?,?)`, u.Name, u.Phone, u.IsOwner, time.Now().UTC().Format(time.RFC3339))
		if err != nil {
			return err
		}
		if u.ID, err = r.LastInsertId(); err != nil {
			return err
		}
	} else if _, err := tx.Exec(`UPDATE users SET name=?,phone=?,is_owner=? WHERE id=?`, u.Name, u.Phone, u.IsOwner, u.ID); err != nil {
		return err
	}
	if u.IsOwner {
		if _, err := tx.Exec(`UPDATE users SET is_owner=0 WHERE id<>?`, u.ID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) DeleteUser(id int64) error {
	_, err := s.db.Exec(`DELETE FROM users WHERE id=?`, id)
	return err
}

// Owner devuelve nil,nil si no hay dueño.
func (s *Store) Owner() (*User, error) {
	us, err := s.ListUsers()
	for i := range us {
		if us[i].IsOwner {
			return &us[i], err
		}
	}
	return nil, err
}
