package server

import (
	"encoding/json"
	"path"
	"regexp"
	"strconv"
	"strings"

	"bletonfc/vscode_tasks_menu/internal/agentchat/uce"
)

var uceCollectMatchHeading = regexp.MustCompile(`(?m)^## ([^\s:]+):(\d+)\s*$`)
var uceCollectQuery = regexp.MustCompile("(?m)^Query: `([^`]*)`\\s*$")
var uceCollectRegex = regexp.MustCompile(`(?im)^Regex:\s*(true|false)\s*package server

import (
	"encoding/json"
	"path"
	"regexp"
	"strconv"
	"strings"

	"bletonfc/vscode_tasks_menu/internal/agentchat/uce"
)

var uceCollectMatchHeading = regexp.MustCompile(`(?m)^## ([^\s:]+):(\d+)\s*$`)
var uceCollectQuery = regexp.MustCompile("(?m)^Query: `([^`]*)`\\s*$")
var uceCollectRegex = regexp.MustCompile()
var uceCollectStatus = regexp.MustCompile(`(?m)^(?:Search execution status|Coverage status):\s*([A-Z]+)\s*$`)

func parseUCECollectSearchReport(raw string) (query, pattern string, regexMode, exact, complete bool) {
	q := uceCollectQuery.FindStringSubmatch(raw)
	if len(q) != 2 {
		return "", "", false, false, false
	}
	query = q[1]
	rm := uceCollectRegex.FindStringSubmatch(raw)
	if len(rm)!=2{return "", "", false, false, false}
	regexMode = strings.EqualFold(rm[1],"true")
	pattern = query
	if regexMode {
		if err := uce.ValidateRegex(query); err != nil {
			return "", "", false, false, false
		}
	}
	for _, match := range uceCollectStatus.FindAllStringSubmatch(raw, -1) {
		if match[1] != "COMPLETED" && match[1] != "VERIFIED" {
			return "", "", false, false, false
		}
		complete = true
	}
	if strings.Contains(raw, "[PARTIAL RESULT") || strings.Contains(raw, "[TRUNCATED") {
		complete = false
	}
	return query, pattern, regexMode, true, complete
}

func parseUCECollectMatchSpans(raw string) map[string][]uce.Span {
	out := map[string][]uce.Span{}
	for _, match := range uceCollectMatchHeading.FindAllStringSubmatch(raw, -1) {
		line, err := strconv.Atoi(match[2])
		if err != nil || line < 1 || strings.ContainsAny(match[1], "\\\x00") || strings.HasPrefix(match[1], "/") {
			continue
		}
		clean := path.Clean(match[1])
		if clean == "." || strings.HasPrefix(clean, "..") {
			continue
		}
		out[clean] = append(out[clean], uce.Span{Start: line, End: line})
	}
	return out
}

func observedStatus(observed string) string {
	var probe struct {
		Status string `json:"status"`
	}
	if json.Unmarshal([]byte(observed), &probe) != nil {
		return ""
	}
	return probe.Status
}

func uceCollectSourcePath(title, raw string) string {
	if match := uceCollectQuery.FindStringSubmatch(raw); len(match) == 2 && !strings.ContainsAny(match[1], "\\\x00") {
		return path.Clean(match[1])
	}
	if match := regexp.MustCompile("(?m)^Path: `([^`]+)`\\s*$").FindStringSubmatch(raw); len(match) == 2 {
		return path.Clean(match[1])
	}
	return path.Clean(title)
}
