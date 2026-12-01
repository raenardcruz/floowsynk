package DB

import (
	"sync"
	"time"
)

type AppSetting struct {
	Key       string    `gorm:"primaryKey;type:varchar(100)" json:"key"`
	Value     string    `gorm:"type:text" json:"value"`
	UpdatedAt time.Time `json:"updatedAt"`
}

const (
	SettingAntigravityAPIKey       = "antigravity_api_key"
	SettingAntigravityModel        = "antigravity_model"
	SettingAntigravityMode         = "antigravity_mode"
	SettingAntigravityLocalURL     = "antigravity_local_url"
	SettingAntigravityGeminiModels = "antigravity_gemini_models"

	SettingRagOllamaBaseURL   = "rag_ollama_base_url"
	SettingRagEmbeddingModel  = "rag_embedding_model"
	SettingRagChatModel       = "rag_chat_model"
	SettingRagLLMConnectionID = "rag_llm_connection_id"
)

var (
	inMemorySettingsMu sync.RWMutex
	inMemorySettings   = make(map[string]string)
)

func (db *DatabaseConnection) GetSettingWithPresence(key string) (string, bool) {
	if db != nil && db.conn != nil {
		var setting AppSetting
		res := db.conn.Where("key = ?", key).Limit(1).Find(&setting)
		if res.Error == nil && res.RowsAffected > 0 {
			return setting.Value, true
		}
	}
	inMemorySettingsMu.RLock()
	val, ok := inMemorySettings[key]
	inMemorySettingsMu.RUnlock()
	return val, ok
}

func (db *DatabaseConnection) GetSetting(key string) (string, error) {
	val, _ := db.GetSettingWithPresence(key)
	return val, nil
}

func (db *DatabaseConnection) SetSetting(key string, value string) error {
	inMemorySettingsMu.Lock()
	inMemorySettings[key] = value
	inMemorySettingsMu.Unlock()

	if db != nil && db.conn != nil {
		setting := AppSetting{
			Key:       key,
			Value:     value,
			UpdatedAt: time.Now().UTC(),
		}
		return db.conn.Save(&setting).Error
	}
	return nil
}

func (db *DatabaseConnection) DeleteSetting(key string) error {
	inMemorySettingsMu.Lock()
	delete(inMemorySettings, key)
	inMemorySettingsMu.Unlock()

	if db != nil && db.conn != nil {
		return db.conn.Where("key = ?", key).Delete(&AppSetting{}).Error
	}
	return nil
}
