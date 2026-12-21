package cmd

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/CaptainCore/captaincore/config"
	"github.com/CaptainCore/captaincore/models"
	"github.com/spf13/cobra"
)

var statsDeployCmd = &cobra.Command{
	Use:   "stats-deploy <site>",
	Short: "Deploys Fathom tracker to a site",
	Args: func(cmd *cobra.Command, args []string) error {
		if len(args) < 1 {
			return errors.New("requires a <site> argument")
		}
		return nil
	},
	Run: func(cmd *cobra.Command, args []string) {
		// Check for bulk/target mode
		if strings.HasPrefix(args[0], "@production") || strings.HasPrefix(args[0], "@staging") || strings.HasPrefix(args[0], "@all") || len(args) > 1 {
			resolveCommand(cmd, args)
			return
		}
		resolveNativeOrWP(cmd, args, statsDeployNative)
	},
}

// statsDeployNative implements `captaincore stats-deploy <site>` natively in Go.
func statsDeployNative(cmd *cobra.Command, args []string) {
	colorRed := "\033[31m"
	colorNormal := "\033[39m"

	sa := parseSiteArgument(args[0])
	site, err := sa.LookupSite()
	if err != nil || site == nil {
		fmt.Fprintf(os.Stderr, "%sError:%s Site '%s' not found.\n", colorRed, colorNormal, sa.SiteName)
		return
	}

	env, err := sa.LookupEnvironment(site.SiteID)
	if err != nil || env == nil {
		fmt.Fprintf(os.Stderr, "%sError:%s Environment not found.\n", colorRed, colorNormal)
		return
	}

	if env.Address == "" {
		fmt.Fprintf(os.Stderr, "%sError:%s Environment not found for '%s'.\n", colorRed, colorNormal, site.Name)
		return
	}

	if !isSSHProtocol(env.Protocol) {
		fmt.Fprintf(os.Stderr, "%sError:%s SSH not supported (Protocol is %s).\n", colorRed, colorNormal, env.Protocol)
		return
	}

	_, _, captain, err := loadCaptainConfig()
	if err != nil || captain == nil {
		fmt.Println("Error: Configuration file not found.")
		return
	}

	// Content directory as the site reported it on sync (Bedrock "app",
	// Freighter "content/<id>"), falling back to wp-content.
	wpContent := env.WPContentDir(site)

	// Build fathom arguments (empty array removes the tracker when disabled)
	envDetails := env.ParseDetails()
	fathomAnalytics := "[]"
	if !envDetails.FathomDisabled && envDetails.Fathom != nil && string(envDetails.Fathom) != "null" && string(envDetails.Fathom) != "" {
		fathomAnalytics = string(envDetails.Fathom)
	}

	fathomArgumentsB64 := buildFathomArguments(fathomAnalytics, captain)

	siteEnvArg := fmt.Sprintf("%s-%s", site.Site, sa.Environment)
	sshCmd := exec.Command("captaincore", "ssh", siteEnvArg,
		"--script=deploy-fathom",
		"--captain-id="+captainID,
		"--",
		"--wp_content="+wpContent,
		"--fathom_arguments="+fathomArgumentsB64)
	sshCmd.Stdout = os.Stdout
	sshCmd.Stderr = os.Stderr
	sshCmd.Run()
}

// buildFathomArguments encodes the deploy-fathom payload for an authoritative JSON array of Fathom entries.
func buildFathomArguments(fathomJSON string, captain *config.CaptainConfig) string {
	trackerURL := getVarString(captain, "captaincore_tracker_url")
	brandingAuthor := getVarString(captain, "captaincore_branding_author")
	brandingAuthorURI := getVarString(captain, "captaincore_branding_author_uri")
	brandingSlug := getVarString(captain, "captaincore_branding_slug")

	fathomArguments := fmt.Sprintf("id=%s\ntracker_url=%s\nbranding_author=%s\nbranding_author_uri=%s\nbranding_slug=%s",
		fathomJSON, trackerURL, brandingAuthor, brandingAuthorURI, brandingSlug)
	return base64.StdEncoding.EncodeToString([]byte(fathomArguments))
}

// parseFathomRepair extracts the Manager's authoritative `fathom_repair` JSON array
// from a sync-data API response. Returns ok=false when no repair was requested.
func parseFathomRepair(resp []byte) (string, int, bool) {
	if len(resp) == 0 {
		return "", 0, false
	}
	var envelope struct {
		FathomRepair *json.RawMessage `json:"fathom_repair"`
	}
	if json.Unmarshal(resp, &envelope) != nil || envelope.FathomRepair == nil {
		return "", 0, false
	}
	trimmed := strings.TrimSpace(string(*envelope.FathomRepair))
	if trimmed == "" || trimmed == "null" {
		return "", 0, false
	}
	var entries []map[string]interface{}
	if json.Unmarshal([]byte(trimmed), &entries) != nil {
		return "", 0, false
	}
	normalized, err := json.Marshal(entries)
	if err != nil {
		return "", 0, false
	}
	return string(normalized), len(entries), true
}

// repairFathomFromSyncResponse re-deploys Fathom tracking when Manager's sync-data
// response reports drift (missing/empty production option, missing MU-plugin, or a
// leaked code on staging). Uses Manager's authoritative payload rather than local SQLite.
func repairFathomFromSyncResponse(siteArg string, wpContent string, resp []byte, captain *config.CaptainConfig, environmentID uint, quiet bool) {
	repairJSON, count, ok := parseFathomRepair(resp)
	if !ok {
		return
	}
	if wpContent == "" {
		wpContent = "wp-content"
	}
	b64 := buildFathomArguments(repairJSON, captain)
	sshCmd := exec.Command("captaincore", "ssh", siteArg,
		"--script=deploy-fathom",
		"--captain-id="+captainID,
		"--",
		"--wp_content="+wpContent,
		"--fathom_arguments="+b64)
	out, err := sshCmd.CombinedOutput()
	if err != nil {
		if !quiet {
			fmt.Printf("Fathom auto-repair failed: %s\n", trimOutput(strings.TrimSpace(string(out))))
		}
		return
	}
	// Keep local SQLite aligned with Manager's authoritative value.
	if envRec, err := models.GetEnvironmentByID(environmentID); err == nil && envRec != nil {
		var det map[string]interface{}
		if envRec.Details != "" {
			json.Unmarshal([]byte(envRec.Details), &det)
		}
		if det == nil {
			det = make(map[string]interface{})
		}
		var parsed interface{}
		if json.Unmarshal([]byte(repairJSON), &parsed) == nil {
			det["fathom"] = parsed
			det["fathom_live"] = parsed
			if b, err := json.Marshal(det); err == nil {
				models.DB.Model(&models.Environment{}).Where("environment_id = ?", environmentID).Update("details", string(b))
			}
		}
	}
	if !quiet {
		if count == 0 {
			fmt.Println("Fathom tracking: removed option and MU-plugin")
		} else {
			fmt.Printf("Fathom tracking: auto-repaired (%d entry/entries)\n", count)
		}
	}
}

func init() {
	statsDeployCmd.Flags().IntVarP(&flagParallel, "parallel", "p", 10, "Number of sites to run at same time")
	rootCmd.AddCommand(statsDeployCmd)
}
