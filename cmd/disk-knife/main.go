package main

import (
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

// Version information
const (
	Version     = "1.0.0"
	ProgramName = "disk-knife"
)

// Global configuration
var cfg = &Config{}

type Config struct {
	TargetPath     string
	Depth          int
	TopN           int
	OutputFormat   string
	ExcludePatterns []string
	IncludeHidden  bool
	MinFileSize    int64
	JSONOutput     bool
	FindDuplicates bool
	WatchMode      bool
	WatchInterval  int
	ReportPath     string
	SortBy         string
}

// Entry represents a file or directory entry
type Entry struct {
	Path      string `json:"path"`
	Name      string `json:"name"`
	Size      int64  `json:"size"`
	IsDir     bool   `json:"is_dir"`
	Mode      string `json:"mode"`
	ModTime   string `json:"mod_time"`
	Depth     int    `json:"depth"`
	Children  int    `json:"children_count,omitempty"`
	ChildrenSize int64 `json:"children_size,omitempty"`
}

// ScanResult holds the complete scan result
type ScanResult struct {
	ScanPath      string            `json:"scan_path"`
	ScanTime      string            `json:"scan_time"`
	TotalSize     int64             `json:"total_size"`
	TotalFiles    int64             `json:"total_files"`
	TotalDirs     int64             `json:"total_dirs"`
	LargestFiles  []Entry           `json:"largest_files"`
	LargestDirs   []DirNode         `json:"largest_dirs"`
	Duplicates    []DuplicateGroup  `json:"duplicates,omitempty"`
	TopLevelStats []Entry           `json:"top_level_stats"`
}

// DirNode represents a directory with its total size
type DirNode struct {
	Path  string `json:"path"`
	Name  string `json:"name"`
	Size  int64  `json:"size"`
	Files int    `json:"file_count"`
}

// DuplicateGroup represents a group of duplicate files
type DuplicateGroup struct {
	Hash  string   `json:"hash"`
	Size  int64    `json:"size"`
	Files []string `json:"files"`
}

var rootCmd = &cobra.Command{
	Use:   "disk-knife <path>",
	Short: "disk-knife - Smart disk usage analyzer and cleanup assistant",
	Long: `disk-knife is a powerful disk usage analyzer that helps you understand
where your disk space is being used. It scans directories, identifies large
files and folders, finds duplicates, and provides actionable cleanup suggestions.`,
	Args: cobra.ExactArgs(1),
	RunE: runScan,
}

func init() {
	rootCmd.Version = Version
	rootCmd.Flags().IntVarP(&cfg.Depth, "depth", "d", 999, "max directory depth to scan")
	rootCmd.Flags().IntVarP(&cfg.TopN, "top", "n", 20, "show top N largest files")
	rootCmd.Flags().StringVarP(&cfg.OutputFormat, "format", "f", "text", "output format: text, json, tree")
	rootCmd.Flags().StringSliceVarP(&cfg.ExcludePatterns, "exclude", "e", []string{}, "exclude patterns (e.g., --exclude '*.tmp' --exclude 'node_modules')")
	rootCmd.Flags().BoolVarP(&cfg.IncludeHidden, "all", "a", false, "include hidden files and directories")
	rootCmd.Flags().Int64VarP(&cfg.MinFileSize, "min-size", "m", 0, "minimum file size to report (bytes)")
	rootCmd.Flags().BoolVar(&cfg.FindDuplicates, "duplicates", false, "find duplicate files")
	rootCmd.Flags().BoolVarP(&cfg.WatchMode, "watch", "w", false, "watch mode: re-scan periodically")
	rootCmd.Flags().IntVarP(&cfg.WatchInterval, "interval", "i", 60, "watch interval in seconds")
	rootCmd.Flags().StringVarP(&cfg.ReportPath, "report", "r", "", "save report to file")
	rootCmd.Flags().StringVar(&cfg.SortBy, "sort", "size", "sort by: size, name, time")
}

func main() {
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}

// runScan is the main entry point
func runScan(cmd *cobra.Command, args []string) error {
	cfg.TargetPath = args[0]

	// Resolve absolute path
	absPath, err := filepath.Abs(cfg.TargetPath)
	if err != nil {
		return fmt.Errorf("invalid path: %w", err)
	}

	// Create reports directory
	if err := os.MkdirAll("reports", 0755); err != nil {
		log.Printf("Warning: could not create reports directory: %v", err)
	}

	fmt.Printf("🔍 disk-knife v%s - Scanning: %s\n\n", Version, absPath)

	result, err := performScan(absPath)
	if err != nil {
		return err
	}

	// Output results
	switch cfg.OutputFormat {
	case "json":
		outputJSON(result)
	case "tree":
		outputTree(absPath, result)
	default:
		outputText(result)
	}

	// Save report if requested
	if cfg.ReportPath != "" {
		saveReport(result, cfg.ReportPath)
	}

	// Watch mode
	if cfg.WatchMode {
		runWatch(absPath, result)
	}

	return nil
}

// performScan runs the directory scan
func performScan(path string) (*ScanResult, error) {
	startTime := time.Now()

	result := &ScanResult{
		ScanPath: path,
		ScanTime: startTime.Format(time.RFC3339),
	}

	// Channel for file processing
	fileChan := make(chan *Entry, 1000)
	doneChan := make(chan struct{})

	// Collect all entries
	var allFiles []*Entry
	var allDirs []*DirNode

	// Track directory sizes
	dirSizes := make(map[string]*DirNode)
	dirFileCounts := make(map[string]int)

	go func() {
		for entry := range fileChan {
			if entry.IsDir {
				node := &DirNode{
					Path:  entry.Path,
					Name:  entry.Name,
					Size:  entry.Size,
					Files: entry.Children,
				}
				allDirs = append(allDirs, node)
				dirSizes[entry.Path] = node
			} else {
				allFiles = append(allFiles, entry)
				result.TotalFiles++
				result.TotalSize += entry.Size
			}
		}
		close(doneChan)
	}()

	// Walk directory tree
	err := walkDir(path, 0, fileChan, dirFileCounts)
	if err != nil {
		return nil, err
	}

	close(fileChan)
	<-doneChan

	// Calculate top-level stats (immediate children of scan root)
	rootChildren := make(map[string]*Entry)
	for _, entry := range allFiles {
		rel, _ := filepath.Rel(path, entry.Path)
		parts := strings.SplitN(rel, string(filepath.Separator), 2)
		if len(parts) > 0 {
			name := parts[0]
			if _, exists := rootChildren[name]; !exists {
				rootChildren[name] = &Entry{Name: name, Size: 0, IsDir: false}
			}
			rootChildren[name].Size += entry.Size
		}
	}
	for _, entry := range allDirs {
		rel, _ := filepath.Rel(path, entry.Path)
		if rel == "." {
			continue
		}
		parts := strings.SplitN(rel, string(filepath.Separator), 2)
		if len(parts) > 0 {
			name := parts[0]
			if _, exists := rootChildren[name]; !exists {
				rootChildren[name] = &Entry{Name: name, Size: 0, IsDir: true}
			}
			rootChildren[name].Size += entry.Size
		}
	}
	for name, entry := range rootChildren {
		entry.Path = filepath.Join(path, name)
		result.TopLevelStats = append(result.TopLevelStats, *entry)
	}

	// Sort top-level by size
	sort.Slice(result.TopLevelStats, func(i, j int) bool {
		return result.TopLevelStats[i].Size > result.TopLevelStats[j].Size
	})

	// Find largest files
	var largestFiles []Entry
	for _, f := range allFiles {
		if f.Size >= cfg.MinFileSize {
			largestFiles = append(largestFiles, *f)
		}
	}
	sort.Slice(largestFiles, func(i, j int) bool {
		return largestFiles[i].Size > largestFiles[j].Size
	})
	if len(largestFiles) > cfg.TopN {
		largestFiles = largestFiles[:cfg.TopN]
	}
	result.LargestFiles = largestFiles

	// Find largest directories
	sort.Slice(allDirs, func(i, j int) bool {
		return allDirs[i].Size > allDirs[j].Size
	})
	topNDirs := cfg.TopN
	if topNDirs > len(allDirs) {
		topNDirs = len(allDirs)
	}
	for i := 0; i < topNDirs; i++ {
		result.LargestDirs = append(result.LargestDirs, *allDirs[i])
	}

	// Count total directories
	result.TotalDirs = int64(len(allDirs))

	// Find duplicates if requested
	if cfg.FindDuplicates {
		result.Duplicates = findDuplicates(allFiles)
	}

	elapsed := time.Since(startTime)
	fmt.Printf("✅ Scan complete in %v — %s files, %s dirs, %s total\n\n",
		elapsed.Round(time.Millisecond), formatInt(result.TotalFiles), formatInt(result.TotalDirs), formatSize(result.TotalSize))

	return result, nil
}

// walkDir recursively walks a directory
func walkDir(path string, depth int, fileChan chan<- *Entry, dirFileCounts map[string]int) error {
	if depth > cfg.Depth {
		return nil
	}

	entries, err := os.ReadDir(path)
	if err != nil {
		// Skip permission denied etc.
		return nil
	}

	var totalSize int64
	var fileCount int
	var childDirs []os.FileInfo

	// First pass: collect all entries
	for _, entry := range entries {
		name := entry.Name()

		// Skip hidden files unless requested
		if strings.HasPrefix(name, ".") && !cfg.IncludeHidden {
			continue
		}

		// Check exclude patterns
		if shouldExclude(name) {
			continue
		}

		info, err := entry.Info()
		if err != nil {
			continue
		}

		if entry.IsDir() {
			childDirs = append(childDirs, info)
		} else {
			fileCount++
			totalSize += info.Size()
			fileChan <- &Entry{
				Path:    filepath.Join(path, name),
				Name:    name,
				Size:    info.Size(),
				IsDir:   false,
				Mode:    info.Mode().String(),
				ModTime: info.ModTime().Format(time.RFC3339),
				Depth:   depth,
			}
		}
	}

	// Send directory entry
	if depth > 0 || cfg.IncludeHidden {
		dirSize := calculateDirSize(path)
		fileChan <- &Entry{
			Path:      path,
			Name:      filepath.Base(path),
			Size:      dirSize,
			IsDir:     true,
			Mode:      "drwxr-xr-x",
			ModTime:   time.Now().Format(time.RFC3339),
			Depth:     depth,
			Children:  fileCount,
		}
	}

	// Recurse into subdirectories
	for _, info := range childDirs {
		subPath := filepath.Join(path, info.Name())
		if err := walkDir(subPath, depth+1, fileChan, dirFileCounts); err != nil {
			continue
		}
	}

	return nil
}

// calculateDirSize calculates total size of a directory
func calculateDirSize(path string) int64 {
	var size int64
	filepath.Walk(path, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		if !info.IsDir() {
			size += info.Size()
		}
		return nil
	})
	return size
}

// shouldExclude checks if a file/dir matches exclude patterns
func shouldExclude(name string) bool {
	for _, pattern := range cfg.ExcludePatterns {
		if strings.Contains(name, pattern) {
			return true
		}
	}
	return false
}

// findDuplicates finds duplicate files by MD5 hash
func findDuplicates(files []*Entry) []DuplicateGroup {
	// Group by size first (optimization)
	sizeGroups := make(map[int64][]*Entry)
	for _, f := range files {
		if f.Size > 0 { // Skip empty files
			sizeGroups[f.Size] = append(sizeGroups[f.Size], f)
		}
	}

	// Hash files in same-size groups
	hashGroups := make(map[string][]string)
	for size, sameSize := range sizeGroups {
		if len(sameSize) < 2 {
			continue
		}
		for _, f := range sameSize {
			hash := hashFile(f.Path)
			if hash != "" {
				key := fmt.Sprintf("%d-%s", size, hash)
				hashGroups[key] = append(hashGroups[key], f.Path)
			}
		}
	}

	var duplicates []DuplicateGroup
	for key, paths := range hashGroups {
		if len(paths) < 2 {
			continue
		}
		parts := strings.Split(key, "-")
		if len(parts) < 2 {
			continue
		}
		hash := parts[len(parts)-1]
		sizeStr := strings.Join(parts[:len(parts)-1], "-")
		var size int64
		fmt.Sscanf(sizeStr, "%d", &size)
		duplicates = append(duplicates, DuplicateGroup{
			Hash:  hash,
			Size:  size,
			Files: paths,
		})
	}

	// Sort by total wasted space
	sort.Slice(duplicates, func(i, j int) bool {
		return (int64(len(duplicates[i].Files))-1)*duplicates[i].Size >
			(int64(len(duplicates[j].Files))-1)*duplicates[j].Size
	})

	return duplicates
}

// hashFile computes MD5 hash of a file
func hashFile(path string) string {
	file, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer file.Close()

	hash := md5.New()
	if _, err := io.Copy(hash, file); err != nil {
		return ""
	}
	return hex.EncodeToString(hash.Sum(nil))
}

// formatSize converts bytes to human readable format
func formatSize(size int64) string {
	const unit = 1024
	if size < unit {
		return fmt.Sprintf("%d B", size)
	}
	div, exp := int64(unit), 0
	for n := size / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(size)/float64(div), "KMGTPE"[exp])
}

// formatInt adds thousands separators to an int64
func formatInt(n int64) string {
	s := fmt.Sprintf("%d", n)
	if n < 1000 {
		return s
	}
	var result []byte
	for i, c := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			result = append(result, ',')
		}
		result = append(result, byte(c))
	}
	return string(result)
}

// outputText prints text-formatted results
func outputText(result *ScanResult) {
	// Top-level summary
	fmt.Printf("%-40s %15s\n", "📁 Directory", "Size")
	fmt.Printf("%-40s %15s\n", repeat("─", 40), repeat("─", 15))
	for _, e := range result.TopLevelStats {
		icon := "📄"
		if e.IsDir {
			icon = "📂"
		}
		fmt.Printf("%s %-38s %15s\n", icon, truncate(e.Name, 38), formatSize(e.Size))
	}
	fmt.Println()

	// Largest directories
	fmt.Printf("\n🗂  Largest Directories (top %d by size)\n", len(result.LargestDirs))
	fmt.Printf("%-10s %-10s %s\n", "SIZE", "FILES", "PATH")
	fmt.Printf("%-10s %-10s %s\n", repeat("─", 10), repeat("─", 10), repeat("─", 50))
	for _, d := range result.LargestDirs {
		rel, _ := filepath.Rel(result.ScanPath, d.Path)
		if rel == "." {
			rel = d.Path
		}
		fmt.Printf("%-10s %-10d %s\n", formatSize(d.Size), d.Files, truncate(rel, 50))
	}

	// Largest files
	fmt.Printf("\n📄 Largest Files (top %d by size)\n", len(result.LargestFiles))
	fmt.Printf("%-12s %-20s %s\n", "SIZE", "MODIFIED", "PATH")
	fmt.Printf("%-12s %-20s %s\n", repeat("─", 12), repeat("─", 20), repeat("─", 50))
	for _, f := range result.LargestFiles {
		rel, _ := filepath.Rel(result.ScanPath, f.Path)
		fmt.Printf("%-12s %-20s %s\n", formatSize(f.Size), f.ModTime[:10], truncate(rel, 50))
	}

	// Duplicates
	if len(result.Duplicates) > 0 {
		fmt.Printf("\n🔁 Duplicate Files (%d groups)\n", len(result.Duplicates))
		fmt.Printf("%-12s %-12s %s\n", "SIZE", "WASTED", "FILE (first of group)")
		fmt.Printf("%-12s %-12s %s\n", repeat("─", 12), repeat("─", 12), repeat("─", 60))
		for _, group := range result.Duplicates {
			wasted := int64(len(group.Files)-1) * group.Size
			rel, _ := filepath.Rel(result.ScanPath, group.Files[0])
			fmt.Printf("%-12s %-12s %s\n", formatSize(group.Size), formatSize(wasted), truncate(rel, 60))
		}
	}

	// Cleanup suggestions
	fmt.Printf("\n🧹 Cleanup Suggestions\n")
	fmt.Printf("%s\n", repeat("─", 70))
	suggestCleanup(result)
}

// outputJSON prints JSON-formatted results
func outputJSON(result *ScanResult) {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(result); err != nil {
		log.Fatalf("JSON encoding failed: %v", err)
	}
}

// outputTree prints tree-formatted results
func outputTree(rootPath string, result *ScanResult) {
	fmt.Printf("%s/\n", filepath.Base(rootPath))
	printTreeDir(rootPath, 1, result)
}

func printTreeDir(path string, depth int, result *ScanResult) {
	entries, err := os.ReadDir(path)
	if err != nil {
		return
	}

	var dirs []os.FileInfo
	var files []os.FileInfo

	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, ".") && !cfg.IncludeHidden {
			continue
		}
		if shouldExclude(name) {
			continue
		}
		info, _ := e.Info()
		if e.IsDir() {
			dirs = append(dirs, info)
		} else {
			files = append(files, info)
		}
	}

	// Print dirs first
	for i, d := range dirs {
		isLast := i == len(dirs)+len(files)-1
		prefix := ""
		if depth > 0 {
			if isLast {
				prefix = "└── 📂 "
			} else {
				prefix = "├── 📂 "
			}
		}
		subPath := filepath.Join(path, d.Name())
		size := calculateDirSize(subPath)
		fmt.Printf("%s%s/ (%s)\n", prefix, d.Name(), formatSize(size))
		printTreeDir(subPath, depth+1, result)
	}

	// Print files
	for i, f := range files {
		isLast := i == len(files)-1
		prefix := ""
		if depth > 0 {
			if isLast {
				prefix = "└── 📄 "
			} else {
				prefix = "├── 📄 "
			}
		}
		fmt.Printf("%s%s (%s)\n", prefix, f.Name(), formatSize(f.Size()))
	}
}

// suggestCleanup prints actionable cleanup suggestions
func suggestCleanup(result *ScanResult) {
	var suggestions []string

	// 1. Large duplicate groups
	if len(result.Duplicates) > 0 {
		var totalWasted int64
		for _, g := range result.Duplicates {
			if len(g.Files) > 1 {
				totalWasted += int64(len(g.Files)-1) * g.Size
			}
		}
		if totalWasted > 0 {
			suggestions = append(suggestions,
				fmt.Sprintf("  • Remove duplicate files to reclaim %s", formatSize(totalWasted)))
		}
	}

	// 2. Largest directories that could be cleaned
	for _, d := range result.LargestDirs[:3] {
		name := strings.ToLower(filepath.Base(d.Path))
		if strings.Contains(name, "node_modules") ||
			strings.Contains(name, "__pycache__") ||
			strings.Contains(name, ".cache") ||
			strings.Contains(name, "vendor") {
			suggestions = append(suggestions,
				fmt.Sprintf("  • Clean %s: %s", filepath.Base(d.Path), formatSize(d.Size)))
		}
	}

	// 3. Old large files
	for _, f := range result.LargestFiles {
		age := time.Since(parseModTime(f.ModTime))
		if age > 365*24*time.Hour && f.Size > 100*1024*1024 {
			suggestions = append(suggestions,
				fmt.Sprintf("  • Archive or delete old file (%s old): %s", formatAge(age), truncate(filepath.Base(f.Path), 40)))
		}
	}

	if len(suggestions) == 0 {
		fmt.Println("  ✅ No obvious cleanup candidates found.")
	} else {
		for _, s := range suggestions {
			fmt.Println(s)
		}
	}

	fmt.Println()
	fmt.Println("  💡 Tip: Use --duplicates to find all duplicate files")
	fmt.Println("  💡 Tip: Use --exclude 'pattern' to skip directories during scan")
}

func parseModTime(s string) time.Time {
	t, _ := time.Parse(time.RFC3339, s)
	return t
}

func formatAge(d time.Duration) string {
	days := int(d.Hours() / 24)
	if days > 365 {
		return fmt.Sprintf("%d years", days/365)
	}
	if days > 30 {
		return fmt.Sprintf("%d months", days/30)
	}
	return fmt.Sprintf("%d days", days)
}

// truncate shortens a string to maxLen
func truncate(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen-3] + "..."
}

// saveReport saves the scan result to a file
func saveReport(result *ScanResult, path string) {
	var out io.Writer = os.Stdout
	if path != "" {
		f, err := os.Create(path)
		if err != nil {
			log.Printf("Warning: could not save report: %v", err)
			return
		}
		defer f.Close()
		out = f
	}

	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	if err := enc.Encode(result); err != nil {
		log.Printf("Warning: report encoding failed: %v", err)
	}
}

// runWatch periodically re-scans and reports changes
func runWatch(path string, prevResult *ScanResult) {
	fmt.Printf("\n👁️  Watch mode enabled (interval: %ds). Press Ctrl+C to stop.\n\n", cfg.WatchInterval)
	ticker := time.NewTicker(time.Duration(cfg.WatchInterval) * time.Second)
	defer ticker.Stop()

	for {
		<-ticker.C
		fmt.Printf("\n[%s] Re-scanning...\n", time.Now().Format("15:04:05"))
		newResult, err := performScan(path)
		if err != nil {
			log.Printf("Watch scan error: %v", err)
			continue
		}

		// Report changes
		reportChanges(prevResult, newResult)
		prevResult = newResult
	}
}

// reportChanges reports differences between two scans
func reportChanges(prev, curr *ScanResult) {
	if prev.TotalSize != curr.TotalSize {
		diff := curr.TotalSize - prev.TotalSize
		dir := "⬆️"
		if diff < 0 {
			dir = "⬇️"
			diff = -diff
		}
		fmt.Printf("%s Disk usage changed by %s (was %s, now %s)\n",
			dir, formatSize(diff), formatSize(prev.TotalSize), formatSize(curr.TotalSize))
	}

	if prev.TotalFiles != curr.TotalFiles {
		diff := curr.TotalFiles - prev.TotalFiles
		fmt.Printf("📄 File count changed by %+d (was %,d, now %,d)\n", diff, prev.TotalFiles, curr.TotalFiles)
	}

	// Check for new large files
	currPaths := make(map[string]int64)
	for _, f := range curr.LargestFiles {
		currPaths[f.Path] = f.Size
	}
	for _, f := range prev.LargestFiles {
		if _, exists := currPaths[f.Path]; !exists {
			fmt.Printf("🗑️  File removed: %s (%s)\n", truncate(filepath.Base(f.Path), 40), formatSize(f.Size))
		}
	}
}

// repeat returns a string repeated n times
func repeat(s string, n int) string {
	var b strings.Builder
	for i := 0; i < n; i++ {
		b.WriteString(s)
	}
	return b.String()
}
