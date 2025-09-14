package local

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/sabhiram/go-gitignore"
)

// IgnoreChecker handles checking if files should be ignored based on ignore patterns
type IgnoreChecker struct {
	gitIgnore *ignore.GitIgnore
	enabled   bool
	rootPath  string
}

// IgnoreConfig contains configuration for ignore functionality
type IgnoreConfig struct {
	Enabled           bool
	IgnoreFile        string // Custom ignore file path
	FallbackGitignore bool   // Whether to fallback to .gitignore
	ExtraPatterns     []string // Additional ignore patterns
}

// NewIgnoreChecker creates a new IgnoreChecker for the given root path
func NewIgnoreChecker(rootPath string, config IgnoreConfig) (*IgnoreChecker, error) {
	checker := &IgnoreChecker{
		enabled:  config.Enabled,
		rootPath: rootPath,
	}

	if !config.Enabled {
		return checker, nil
	}

	ignoreFile, err := findIgnoreFile(rootPath, config)
	if err != nil {
		return nil, err
	}

	// Compile ignore patterns
	var gitIgnore *ignore.GitIgnore
	if ignoreFile != "" {
		gitIgnore, err = ignore.CompileIgnoreFile(ignoreFile)
		if err != nil {
			return nil, err
		}
	}

	// Add extra patterns if provided
	if len(config.ExtraPatterns) > 0 {
		if gitIgnore == nil {
			gitIgnore = ignore.CompileIgnoreLines(config.ExtraPatterns...)
		} else {
			// Combine existing patterns with extra patterns
			gitIgnore, err = ignore.CompileIgnoreFileAndLines(ignoreFile, config.ExtraPatterns...)
			if err != nil {
				return nil, err
			}
		}
	}

	checker.gitIgnore = gitIgnore
	return checker, nil
}

// ShouldIgnore checks if the given path should be ignored
func (ic *IgnoreChecker) ShouldIgnore(path string) bool {
	if !ic.enabled || ic.gitIgnore == nil {
		return false
	}

	// Convert absolute path to relative path from root
	relativePath, err := filepath.Rel(ic.rootPath, path)
	if err != nil {
		// If we can't get relative path, don't ignore
		return false
	}

	// Normalize path separators for consistent matching
	relativePath = filepath.ToSlash(relativePath)

	// First check the path as-is
	if ic.gitIgnore.MatchesPath(relativePath) {
		return true
	}

	// For directories, also check with trailing slash
	// This handles patterns like "test/" that should match directory "test"
	stat, err := os.Stat(path)
	if err == nil && stat.IsDir() {
		dirPath := relativePath
		if !strings.HasSuffix(dirPath, "/") {
			dirPath += "/"
		}
		if ic.gitIgnore.MatchesPath(dirPath) {
			return true
		}
	}

	return false
}

// findIgnoreFile searches for ignore files in the following order:
// 1. Custom ignore file (if specified)
// 2. .lakefsignore
// 3. .gitignore (if fallback enabled)
func findIgnoreFile(rootPath string, config IgnoreConfig) (string, error) {
	candidates := []string{}

	// Add custom ignore file if specified
	if config.IgnoreFile != "" {
		if filepath.IsAbs(config.IgnoreFile) {
			candidates = append(candidates, config.IgnoreFile)
		} else {
			candidates = append(candidates, filepath.Join(rootPath, config.IgnoreFile))
		}
	}

	// Add standard ignore files
	candidates = append(candidates, filepath.Join(rootPath, ".lakefsignore"))

	if config.FallbackGitignore {
		candidates = append(candidates, filepath.Join(rootPath, ".gitignore"))
	}

	// Return first existing file
	for _, candidate := range candidates {
		if fileExists(candidate) {
			return candidate, nil
		}
	}

	return "", nil
}

// fileExists checks if a file exists
func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

// IsIgnoreFile checks if the given filename is an ignore file
func IsIgnoreFile(filename string) bool {
	base := filepath.Base(filename)
	return base == ".lakefsignore" || base == ".gitignore"
}

// ShouldIgnoreDir checks if an entire directory should be ignored.
// This is an optimization to avoid traversing ignored directories.
func (ic *IgnoreChecker) ShouldIgnoreDir(dirPath string) bool {
	if !ic.enabled || ic.gitIgnore == nil {
		return false
	}

	// Check if directory itself is ignored
	if ic.ShouldIgnore(dirPath) {
		return true
	}

	// Check if directory with trailing slash is ignored (directory-specific patterns)
	dirPathWithSlash := dirPath
	if !strings.HasSuffix(dirPathWithSlash, string(filepath.Separator)) {
		dirPathWithSlash += string(filepath.Separator)
	}

	return ic.ShouldIgnore(dirPathWithSlash)
}

// IgnoredFile represents a file that was ignored
type IgnoredFile struct {
	Path    string
	IsDir   bool
	Pattern string // The pattern that matched this file
}

// FindIgnoredFiles walks through the directory and returns a list of files that would be ignored
func (ic *IgnoreChecker) FindIgnoredFiles(rootPath string) ([]IgnoredFile, error) {
	if !ic.enabled || ic.gitIgnore == nil {
		return nil, nil
	}

	var ignoredFiles []IgnoredFile
	
	err := filepath.Walk(rootPath, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		
		if path == rootPath {
			return nil
		}

		if ic.ShouldIgnore(path) {
			// Get relative path for display
			relativePath, relErr := filepath.Rel(rootPath, path)
			if relErr != nil {
				relativePath = path
			}
			relativePath = filepath.ToSlash(relativePath)

			// Get the matching pattern if possible
			pattern := ""
			if ic.gitIgnore != nil {
				_, matchedPattern := ic.gitIgnore.MatchesPathHow(relativePath)
				if matchedPattern != nil {
					pattern = matchedPattern.Line
				}
			}

			ignoredFiles = append(ignoredFiles, IgnoredFile{
				Path:    relativePath,
				IsDir:   info.IsDir(),
				Pattern: pattern,
			})

			if info.IsDir() {
				return filepath.SkipDir
			}
		}

		return nil
	})

	return ignoredFiles, err
}