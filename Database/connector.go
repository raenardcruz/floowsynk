package DB

import (
	"fmt"
	"sync"
	"time"
)

var (
	inMemoryConnectionsMu sync.RWMutex
	inMemoryConnections   = make(map[string][]Connection)
)

// ResetInMemoryConnections clears the in-memory connection fallback store (used in unit tests).
func ResetInMemoryConnections() {
	inMemoryConnectionsMu.Lock()
	defer inMemoryConnectionsMu.Unlock()
	inMemoryConnections = make(map[string][]Connection)
}

func normalizeConnEnv(env string) string {
	if env == "production" {
		return "production"
	}
	return "staging"
}

type Connection struct {
	ID          string    `gorm:"primaryKey;type:uuid" json:"id"`
	Name        string    `gorm:"type:varchar(100)" json:"name"`
	ConnectorID string    `gorm:"type:varchar(100)" json:"connectorId"`
	AuthType    string    `gorm:"type:varchar(50)" json:"authType"`
	Credentials string    `gorm:"type:text" json:"credentials"` // AES-GCM encrypted hex string
	UserID      string    `gorm:"type:uuid" json:"userId"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
	IsModified  bool      `gorm:"default:false;column:is_modified" json:"isModified"`
}

func (db *DatabaseConnection) AddConnection(conn Connection) error {
	return db.AddConnectionEnv(conn, "staging")
}

func (db *DatabaseConnection) AddConnectionEnv(conn Connection, env string) error {
	if db == nil || db.conn == nil {
		e := normalizeConnEnv(env)
		inMemoryConnectionsMu.Lock()
		defer inMemoryConnectionsMu.Unlock()
		inMemoryConnections[e] = append(inMemoryConnections[e], conn)
		return nil
	}
	tableName := db.TableFor(env, "connections")
	return db.conn.Table(tableName).Create(&conn).Error
}

func (db *DatabaseConnection) SaveConnection(conn *Connection) error {
	return db.SaveConnectionEnv(conn, "staging")
}

func (db *DatabaseConnection) SaveConnectionEnv(conn *Connection, env string) error {
	if db == nil || db.conn == nil {
		if conn == nil {
			return fmt.Errorf("connection is nil")
		}
		e := normalizeConnEnv(env)
		inMemoryConnectionsMu.Lock()
		defer inMemoryConnectionsMu.Unlock()
		list := inMemoryConnections[e]
		for i := range list {
			if list[i].ID == conn.ID {
				list[i] = *conn
				inMemoryConnections[e] = list
				return nil
			}
		}
		inMemoryConnections[e] = append(list, *conn)
		return nil
	}
	tableName := db.TableFor(env, "connections")
	if env == "production" && !conn.IsModified {
		conn.IsModified = true
	}
	return db.conn.Table(tableName).Save(conn).Error
}

func (db *DatabaseConnection) SavePublishedConnection(conn *Connection) error {
	if db == nil || db.conn == nil {
		return db.SaveConnectionEnv(conn, "production")
	}
	conn.IsModified = false
	prodTable := db.TableFor("production", "connections")
	return db.conn.Table(prodTable).Save(conn).Error
}

func (db *DatabaseConnection) GetConnection(id string) (Connection, error) {
	return db.GetConnectionEnv(id, "staging")
}

func (db *DatabaseConnection) GetConnectionEnv(id string, env string) (Connection, error) {
	if db == nil || db.conn == nil {
		e := normalizeConnEnv(env)
		inMemoryConnectionsMu.RLock()
		defer inMemoryConnectionsMu.RUnlock()
		for _, c := range inMemoryConnections[e] {
			if c.ID == id {
				return c, nil
			}
		}
		if e == "staging" {
			for _, c := range inMemoryConnections["production"] {
				if c.ID == id {
					return c, nil
				}
			}
		}
		return Connection{}, fmt.Errorf("connection %s not found", id)
	}
	tableName := db.TableFor(env, "connections")
	var conn Connection
	err := db.conn.Table(tableName).Where("id = ?", id).First(&conn).Error
	if err != nil && env == "staging" {
		// Fallback check in production connection table if missing in staging
		prodTable := db.TableFor("production", "connections")
		if errProd := db.conn.Table(prodTable).Where("id = ?", id).First(&conn).Error; errProd == nil {
			return conn, nil
		}
	}
	return conn, err
}

func (db *DatabaseConnection) ListConnections() ([]Connection, error) {
	return db.ListConnectionsEnv("staging")
}

func (db *DatabaseConnection) ListConnectionsEnv(env string) ([]Connection, error) {
	return db.ListConnectionsByUserEnv("", true, env)
}

func (db *DatabaseConnection) ListConnectionsByUser(userID string, isAdmin bool) ([]Connection, error) {
	return db.ListConnectionsByUserEnv(userID, isAdmin, "staging")
}

func (db *DatabaseConnection) ListConnectionsByUserEnv(userID string, isAdmin bool, env string) ([]Connection, error) {
	if db == nil || db.conn == nil {
		e := normalizeConnEnv(env)
		inMemoryConnectionsMu.RLock()
		defer inMemoryConnectionsMu.RUnlock()
		list := inMemoryConnections[e]
		out := make([]Connection, 0, len(list))
		for _, c := range list {
			if isAdmin || c.UserID == userID {
				out = append(out, c)
			}
		}
		return out, nil
	}
	tableName := db.TableFor(env, "connections")
	var conns []Connection
	query := db.conn.Table(tableName)
	if !isAdmin {
		query = query.Where("user_id = ?", userID)
	}
	err := query.Find(&conns).Error
	return conns, err
}

func (db *DatabaseConnection) UpdateConnection(id, name, credentials string) error {
	return db.UpdateConnectionEnv(id, name, credentials, "staging")
}

func (db *DatabaseConnection) UpdateConnectionEnv(id, name, credentials string, env string) error {
	if db == nil || db.conn == nil {
		e := normalizeConnEnv(env)
		inMemoryConnectionsMu.Lock()
		defer inMemoryConnectionsMu.Unlock()
		list := inMemoryConnections[e]
		for i := range list {
			if list[i].ID == id {
				list[i].Name = name
				if credentials != "" {
					list[i].Credentials = credentials
				}
				list[i].UpdatedAt = time.Now()
				if e == "production" {
					list[i].IsModified = true
				}
				inMemoryConnections[e] = list
				return nil
			}
		}
		return nil
	}
	tableName := db.TableFor(env, "connections")
	updates := map[string]interface{}{
		"name":       name,
		"updated_at": time.Now(),
	}
	if credentials != "" {
		updates["credentials"] = credentials
	}
	if env == "production" {
		updates["is_modified"] = true
	}
	return db.conn.Table(tableName).Where("id = ?", id).Updates(updates).Error
}

func (db *DatabaseConnection) UpdateConnectionName(id, name string) error {
	return db.UpdateConnectionEnv(id, name, "", "staging")
}

func (db *DatabaseConnection) DeleteConnection(id string) error {
	return db.DeleteConnectionEnv(id, "staging")
}

func (db *DatabaseConnection) DeleteConnectionEnv(id string, env string) error {
	return db.DeleteConnectionByUserEnv(id, "", true, env)
}

func (db *DatabaseConnection) DeleteConnectionByUser(id string, userID string, isAdmin bool) error {
	return db.DeleteConnectionByUserEnv(id, userID, isAdmin, "staging")
}

func (db *DatabaseConnection) DeleteConnectionByUserEnv(id string, userID string, isAdmin bool, env string) error {
	if db == nil || db.conn == nil {
		e := normalizeConnEnv(env)
		inMemoryConnectionsMu.Lock()
		defer inMemoryConnectionsMu.Unlock()
		list := inMemoryConnections[e]
		filtered := make([]Connection, 0, len(list))
		for _, c := range list {
			if c.ID == id && (isAdmin || c.UserID == userID) {
				continue
			}
			filtered = append(filtered, c)
		}
		inMemoryConnections[e] = filtered
		return nil
	}
	tableName := db.TableFor(env, "connections")
	query := db.conn.Table(tableName).Where("id = ?", id)
	if !isAdmin {
		query = query.Where("user_id = ?", userID)
	}
	return query.Delete(&Connection{}).Error
}

func (db *DatabaseConnection) RevertConnectionToStaging(id string) error {
	prodTable := db.TableFor("production", "connections")
	return db.conn.Exec(fmt.Sprintf("UPDATE %s SET is_modified = false, updated_at = NOW() WHERE id = ?", prodTable), id).Error
}

