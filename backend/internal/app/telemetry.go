package app

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"securemeet/backend/internal/utils"
	"securemeet/backend/internal/validation"
)

func (a *app) startDetector(ctx context.Context) {
	if _, err := os.Stat(a.cfg.DetectorPath); err != nil {
		logDetectorDisabled()
		return
	}
	go func() {
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		a.scanDetector()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				a.scanDetector()
			}
		}
	}()
}

func logDetectorDisabled() {
	// Absence of the native executable is expected on non-Windows deployments.
}

func (a *app) scanDetector() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, a.cfg.DetectorPath).Output()
	if err != nil {
		return
	}
	var result struct {
		Threats []map[string]any `json:"threats"`
	}
	if json.Unmarshal(output, &result) != nil {
		var list []map[string]any
		if json.Unmarshal(output, &list) != nil {
			return
		}
		result.Threats = list
	}
	a.mu.Lock()
	a.currentThreats = result.Threats
	a.publishTelemetryLocked(map[string]any{
		"timestamp": time.Now().UTC().Format(time.RFC3339Nano),
		"hasThreat": len(result.Threats) > 0, "threatCount": len(result.Threats),
		"threats": result.Threats, "detectorType": "native-cpp", "platform": runtimePlatform(),
	})
	a.mu.Unlock()
}

func runtimePlatform() string {
	switch os.PathSeparator {
	case '\\':
		return "win32"
	default:
		return "unix"
	}
}

func (a *app) telemetryStream(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming is not supported", http.StatusInternalServerError)
		return
	}
	sub := make(chan []byte, 32)
	a.mu.Lock()
	a.telemetrySubs[sub] = struct{}{}
	initial := map[string]any{
		"timestamp": time.Now().UTC().Format(time.RFC3339Nano),
		"hasThreat": len(a.currentThreats) > 0, "threats": a.currentThreats,
	}
	if _, err := os.Stat(a.cfg.DetectorPath); err != nil {
		initial["detectorDisabled"] = true
		initial["platform"] = runtimePlatform()
		initial["message"] = "Native detector not available on this machine"
	} else {
		initial["detectorType"] = "native-cpp"
		initial["platform"] = runtimePlatform()
	}
	a.mu.Unlock()
	defer func() {
		a.mu.Lock()
		delete(a.telemetrySubs, sub)
		a.mu.Unlock()
	}()

	_ = http.NewResponseController(w).SetWriteDeadline(time.Time{})
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	a.writeSSE(w, initial)
	flusher.Flush()
	heartbeat := time.NewTicker(20 * time.Second)
	defer heartbeat.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case event := <-sub:
			_, _ = w.Write(event)
			flusher.Flush()
		case <-heartbeat.C:
			_, _ = w.Write([]byte(": ping\n\n"))
			flusher.Flush()
		}
	}
}

func (a *app) reportTelemetry(w http.ResponseWriter, r *http.Request) {
	var report map[string]any
	if err := utils.DecodeJSON(w, r, &report); err != nil {
		utils.WriteJSON(w, http.StatusBadRequest, map[string]any{"success": false, "error": "Bad request"})
		return
	}
	roomID := validation.NormalizeCode(utils.StringValue(report["roomId"]))
	if roomID == "" {
		utils.WriteJSON(w, http.StatusBadRequest, map[string]any{"success": false, "error": "roomId is required"})
		return
	}
	threats, _ := report["threats"].([]any)
	checks, _ := report["checks"].([]any)
	source := utils.DefaultString(utils.StringValue(report["source"]), "client")
	timestamp := time.Now().UTC().Format(time.RFC3339Nano)
	event := map[string]any{
		"type": "telemetry_report", "roomId": roomID,
		"userId": report["userId"], "connectionId": report["connectionId"],
		"source": source, "hasThreat": len(threats) > 0, "threats": threats,
		"checks": checks, "timestamp": timestamp,
	}
	a.mu.Lock()
	if room := a.rooms[roomID]; room != nil {
		a.broadcastLocked(room, event)
	}
	a.mu.Unlock()
	if len(threats) > 0 {
		incident := map[string]any{
			"timestamp": timestamp, "roomId": roomID, "userId": report["userId"],
			"source": source, "threats": threats, "checks": checks,
		}
		if _, err := a.writeJSONFile("threat_", incident); err != nil {
			utils.WriteJSON(w, http.StatusInternalServerError, map[string]any{"success": false, "error": "Could not save telemetry incident"})
			return
		}
	}
	utils.WriteJSON(w, http.StatusOK, map[string]any{"success": true, "receivedThreats": len(threats)})
}

func (a *app) saveAudit(w http.ResponseWriter, r *http.Request) {
	var report any
	if err := utils.DecodeJSON(w, r, &report); err != nil {
		utils.WriteJSON(w, http.StatusBadRequest, map[string]any{"success": false, "error": "Bad request"})
		return
	}
	filename, err := a.writeJSONFile("Audit_Report_", report)
	if err != nil {
		utils.WriteJSON(w, http.StatusInternalServerError, map[string]any{"success": false, "error": "Could not save audit report"})
		return
	}
	utils.WriteJSON(w, http.StatusOK, map[string]any{"success": true, "filename": filename, "savedPath": filepath.Join(a.cfg.AuditDir, filename)})
}

func (a *app) writeJSONFile(prefix string, value any) (string, error) {
	if err := os.MkdirAll(a.cfg.AuditDir, 0700); err != nil {
		return "", err
	}
	name := prefix + time.Now().UTC().Format("20060102T150405.000000000") + "_" + utils.RandomID(6) + ".json"
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return "", err
	}
	path := filepath.Join(a.cfg.AuditDir, name)
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return "", err
	}
	_, writeErr := file.Write(data)
	closeErr := file.Close()
	if writeErr != nil {
		return "", writeErr
	}
	if closeErr != nil {
		return "", closeErr
	}
	return name, nil
}

func (a *app) publishTelemetryLocked(event map[string]any) {
	data, err := json.Marshal(event)
	if err != nil {
		return
	}
	message := append(append([]byte("data: "), data...), []byte("\n\n")...)
	for sub := range a.telemetrySubs {
		select {
		case sub <- message:
		default:
		}
	}
}
