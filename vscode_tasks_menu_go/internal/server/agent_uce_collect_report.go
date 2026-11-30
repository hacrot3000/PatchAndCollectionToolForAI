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
var uceCollectRegex = regexp.MustCompile(`(?im)^Regex:\s*(true|false)\s*$`)
var uceCollectStatus = regexp.MustCompile(`(?m)^(?:Search execution status|Coverage status):\s*([A-Z]+)\s*$`)

func parseUCECollectSearchReport(raw string) (query, pattern string, regexMode, exact, complete bool) {
	q := uceCollectQuery.FindStringSubmatch(raw)
	if len(q) != 2 {
		return "", "", false, false, false
	}
	query = q[1]
	rm := uceCollectRegex.FindStringSubmatch(raw)
	if len(rm) != 2 { return "", "", false, false, false }
	regexMode = strings.EqualFold(rm[1], "true")
	pattern = query
	if regexMode {
		if err := uce.ValidateRegex(query); err != nil {
			return "", "", false, false, false
		}
	}
	header, _, ok := strings.Cut(raw, "\n=== MATCH DETAILS ===\n")
	if !ok { return "", "", false, false, false }
	statuses := uceCollectStatus.FindAllStringSubmatch(header, -1)
	if len(statuses) != 2 || statuses[0][1] != "COMPLETED" || statuses[1][1] != "VERIFIED" { return "", "", false, false, false }
	for _, match := range statuses {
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

 // Bind the native search details to exact source snapshots, not headings alone.
func verifyUCECollectMatches(raw, query string, regexMode bool, snapshots map[string][]byte) (map[string][]uce.Span, bool) {
	header, details, ok := strings.Cut(raw, "\n=== MATCH DETAILS ===\n")
	if !ok { return nil, false }
	counts := regexp.MustCompile("(?m)^Matches: ([0-9]+)$").FindAllStringSubmatch(header, -1)
	if len(counts) != 1 { return nil, false }
	expected, err := strconv.Atoi(counts[0][1])
	if err != nil || expected < 1 || expected > 8192 { return nil, false }
	var re *regexp.Regexp
	if regexMode {
		re, err = regexp.Compile(query)
		if err != nil || re.MatchString("") { return nil, false }
	}
	matches := func(line string) bool {
		if re != nil { return re.MatchString(line) }
		return strings.Contains(line, query)
	}
	rows := map[string][]string{}
	seen := map[string]map[int]bool{}
	out := map[string][]uce.Span{}
	lines := strings.Split(details, "\n")
	total := 0
	for i := 0; i < len(lines); {
		if lines[i] == "" { i++; continue }
		heading := uceCollectMatchHeading.FindStringSubmatch(lines[i])
		if len(heading) != 3 { return nil, false }
		p := heading[1]
		n, err := strconv.Atoi(heading[2])
		if err != nil || n < 1 || path.Clean(p) != p || p == "." || p == ".." || strings.HasPrefix(p,"../") || strings.HasPrefix(p,"/") || strings.ContainsAny(p,"\\\x00") { return nil, false }
		data, ok := snapshots[p]
		if !ok { return nil, false }
		if _, ok := rows[p]; !ok { rows[p] = uceSourceRows(data); seen[p] = map[int]bool{} }
		if n > len(rows[p]) || seen[p][n] || !matches(rows[p][n-1]) { return nil, false }
		i++
		if i >= len(lines) || lines[i] != "```text" { return nil, false }
		i++
		found := false
		for i < len(lines) && lines[i] != "```" {
			line := lines[i]
			if len(line)<9 || (line[0]!='>' && line[0]!=' ') { return nil, false }
			num, body, ok := strings.Cut(line[1:], ": ")
			row, e := strconv.Atoi(strings.TrimSpace(num))
			if !ok || e != nil || row<1 || row>len(rows[p]) || body!=rows[p][row-1] { return nil, false }
			if line[0]=='>' {
				if row != n || found { return nil, false }
				found = true
			}
			i++
		}
		if i>=len(lines) || !found { return nil, false }
		i++
		seen[p][n]=true
		out[p]=append(out[p],uce.Span{Start:n,End:n})
		total++
		if total>expected { return nil, false }
	}
	if total!=expected { return nil,false }
	for p, fileRows := range rows {
		for i, line := range fileRows {
			if matches(line)!=seen[p][i+1] { return nil,false }
		}
	}
	return out,true
}
