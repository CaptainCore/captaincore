package models

import (
	"encoding/json"
	"strconv"
	"strings"
)

// Environment mirrors captaincore_environments from the PHP schema.
type Environment struct {
	EnvironmentID       uint   `gorm:"primaryKey;column:environment_id;autoIncrement" json:"environment_id,string"`
	SiteID              uint   `gorm:"column:site_id" json:"site_id,string"`
	CreatedAt           string `gorm:"column:created_at" json:"created_at"`
	UpdatedAt           string `gorm:"column:updated_at" json:"updated_at"`
	Environment         string `gorm:"column:environment" json:"environment"`
	Address             string `gorm:"column:address" json:"address"`
	Username            string `gorm:"column:username" json:"username"`
	Password            string `gorm:"column:password" json:"password"`
	Protocol            string `gorm:"column:protocol" json:"protocol"`
	Port                string `gorm:"column:port" json:"port"`
	Fathom              string `gorm:"column:fathom;type:text" json:"fathom"`
	HomeDirectory       string `gorm:"column:home_directory" json:"home_directory"`
	DatabaseName        string `gorm:"column:database_name" json:"database_name"`
	DatabaseUsername    string `gorm:"column:database_username" json:"database_username"`
	DatabasePassword    string `gorm:"column:database_password" json:"database_password"`
	OffloadEnabled      string `gorm:"column:offload_enabled" json:"offload_enabled"`
	OffloadProvider     string `gorm:"column:offload_provider" json:"offload_provider"`
	OffloadAccessKey    string `gorm:"column:offload_access_key" json:"offload_access_key"`
	OffloadSecretKey    string `gorm:"column:offload_secret_key" json:"offload_secret_key"`
	OffloadBucket       string `gorm:"column:offload_bucket" json:"offload_bucket"`
	OffloadPath         string `gorm:"column:offload_path" json:"offload_path"`
	Token               string `gorm:"column:token" json:"token"`
	PHPMemory           string `gorm:"column:php_memory" json:"php_memory"`
	Storage             string `gorm:"column:storage" json:"storage"`
	Visits              string `gorm:"column:visits" json:"visits"`
	Core                string `gorm:"column:core" json:"core"`
	CoreVerifyChecksums string `gorm:"column:core_verify_checksums;default:'1'" json:"core_verify_checksums"`
	SubsiteCount        string `gorm:"column:subsite_count" json:"subsite_count"`
	HomeURL             string `gorm:"column:home_url" json:"home_url"`
	CapturePages        string `gorm:"column:capture_pages;type:text" json:"capture_pages"`
	Themes              string `gorm:"column:themes;type:text" json:"themes"`
	Plugins             string `gorm:"column:plugins;type:text" json:"plugins"`
	Users               string `gorm:"column:users;type:text" json:"users"`
	Details             string `gorm:"column:details;type:text" json:"details"`
	// ServerID is set when the environment runs on one of our own servers
	// (the Manager's server_id): its host is then CaptainCore, whatever the
	// site's provider is.
	ServerID              string `gorm:"column:server_id" json:"server_id"`
	Screenshot            string `gorm:"column:screenshot" json:"screenshot"`
	MonitorEnabled        string `gorm:"column:monitor_enabled" json:"monitor_enabled"`
	UpdatesEnabled        string `gorm:"column:updates_enabled" json:"updates_enabled"`
	UpdatesExcludeThemes  string `gorm:"column:updates_exclude_themes;type:text" json:"updates_exclude_themes"`
	UpdatesExcludePlugins string `gorm:"column:updates_exclude_plugins;type:text" json:"updates_exclude_plugins"`
}

func (Environment) TableName() string {
	return "captaincore_environments"
}

// EnvironmentDetails represents the JSON stored in the environment details column.
type EnvironmentDetails struct {
	Fathom             json.RawMessage   `json:"fathom"`
	Freighter          *FreighterDetails `json:"freighter"`
	Auth               *AuthDetails      `json:"auth"`
	ScreenshotBase     string            `json:"screenshot_base"`
	ConsoleErrors      json.RawMessage   `json:"console_errors"`
	CapturePluginPages []string          `json:"capture_plugin_pages"`
	// WPContent is the content directory relative to the WordPress root as
	// reported by the site itself on sync ("wp-content", "app" on Bedrock,
	// "content/<id>" on a WP Freighter tenant).
	WPContent string `json:"wp_content"`
	// Provider overrides the site-level provider for this environment when set
	// (e.g. "custom" for a standalone external SSH server linked to a Kinsta site).
	Provider string `json:"provider"`
	// Start records the environment stack when managed ("plain" for non-WP / files-only).
	Start string `json:"start"`
	// FathomDisabled is set when an operator explicitly disables Fathom Analytics
	// so stats-generate and sync-data never re-provision or re-deploy the tracker.
	FathomDisabled bool `json:"fathom_disabled"`
}

type AuthDetails struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

// ParseDetails parses the JSON details column.
// WPContentDir returns the site's content directory relative to the WordPress
// root. The value the site reported on its last sync wins; a WP Freighter
// tenant falls back to content/<STACKED_SITE_ID>; everything else is wp-content.
func (e *Environment) WPContentDir(site *Site) string {
	if e != nil {
		if v := strings.Trim(e.ParseDetails().WPContent, "/ "); v != "" && !strings.Contains(v, "..") {
			return v
		}
	}
	if id := site.TenantID(); id != "" {
		return "content/" + id
	}
	return "wp-content"
}

// TenantID returns the WP Freighter tenant id a site runs as (its
// STACKED_SITE_ID environment var), or "" for anything else.
func (s *Site) TenantID() string {
	if s == nil {
		return ""
	}
	d := s.ParseDetails()
	raw := string(d.EnvironmentVars)
	if raw == "" || raw == `""` || raw == "null" {
		return ""
	}
	var vars []struct {
		Key   string `json:"key"`
		Value string `json:"value"`
	}
	if json.Unmarshal(d.EnvironmentVars, &vars) != nil {
		return ""
	}
	for _, v := range vars {
		if (v.Key == "STACKED_ID" || v.Key == "STACKED_SITE_ID") && v.Value != "" {
			return v.Value
		}
	}
	return ""
}

// DatabaseDumpNames lists the database dump file names a site's backup
// snapshots may hold, preferred first. A WP Freighter tenant's vault backup
// writes database-backup-<tenant id>.sql so tenants of one install can back
// up at once; its snapshots from before that hold database-backup.sql.
func (s *Site) DatabaseDumpNames() []string {
	if id := s.TenantID(); id != "" {
		return []string{"database-backup-" + id + ".sql", "database-backup.sql"}
	}
	return []string{"database-backup.sql"}
}

// FreighterDetails is the WP Freighter shape fetch-site-data reports
// (see the network probe there). Only the fields the CLI acts on.
type FreighterDetails struct {
	Role     string `json:"role"`
	TenantID int    `json:"tenant_id"`
	MainURL  string `json:"main_url"`
}

// IsUnmappedTenant reports a WP Freighter tenant with no domain of its own:
// it answers on its host's URL (switched by cookie), so anything keyed on its
// home URL (Fathom trackers, captures, uptime) would describe the host.
func (e *Environment) IsUnmappedTenant() bool {
	f := e.ParseDetails().Freighter
	if f == nil || f.Role != "tenant" || f.MainURL == "" {
		return false
	}
	return strings.TrimRight(f.MainURL, "/") == strings.TrimRight(e.HomeURL, "/")
}

func (e *Environment) ParseDetails() EnvironmentDetails {
	var d EnvironmentDetails
	if e.Details != "" {
		json.Unmarshal([]byte(e.Details), &d)
	}
	return d
}

// FindEnvironmentsBySiteID returns all environments for a given site ID.
func FindEnvironmentsBySiteID(siteID uint) ([]Environment, error) {
	var envs []Environment
	err := DB.Where("site_id = ?", siteID).Find(&envs).Error
	return envs, err
}

// GetEnvironmentNamesBySite returns the lowercased environment names each site
// has rows for, keyed by site_id. The orphan scan compares these with the
// {site}_{id}/{environment} folders on disk.
func GetEnvironmentNamesBySite() (map[uint]map[string]bool, error) {
	var envs []Environment
	if err := DB.Select("site_id", "environment").Find(&envs).Error; err != nil {
		return nil, err
	}
	out := make(map[uint]map[string]bool)
	for _, e := range envs {
		if out[e.SiteID] == nil {
			out[e.SiteID] = make(map[string]bool)
		}
		out[e.SiteID][strings.ToLower(e.Environment)] = true
	}
	return out, nil
}

// UpsertEnvironment inserts or updates an environment record by environment_id.
func UpsertEnvironment(env Environment, skipUsers bool) error {
	var existing Environment
	result := DB.Where("environment_id = ?", env.EnvironmentID).First(&existing)
	if result.Error != nil {
		// Insert new
		return DB.Create(&env).Error
	}
	// Update existing - optionally skip users field
	if skipUsers {
		env.Users = existing.Users
	}
	if err := DB.Model(&existing).Updates(env).Error; err != nil {
		return err
	}
	// GORM Updates(struct) skips empty strings, so explicitly sync clearable
	// update-policy fields when cleared back to "".
	return DB.Model(&existing).Updates(map[string]interface{}{
		"updates_exclude_plugins": env.UpdatesExcludePlugins,
		"updates_exclude_themes":  env.UpdatesExcludeThemes,
	}).Error
}

// DeleteEnvironmentByID removes an environment record by its ID.
func DeleteEnvironmentByID(envID uint) error {
	return DB.Where("environment_id = ?", envID).Delete(&Environment{}).Error
}

// GetEnvironmentByID returns an environment by its ID.
func GetEnvironmentByID(id uint) (*Environment, error) {
	var env Environment
	result := DB.Where("environment_id = ?", id).First(&env)
	if result.Error != nil {
		return nil, result.Error
	}
	return &env, nil
}

// OnOwnServer reports whether the environment runs on one of our servers.
func (e *Environment) OnOwnServer() bool {
	n, err := strconv.Atoi(strings.TrimSpace(e.ServerID))
	return err == nil && n > 0
}
