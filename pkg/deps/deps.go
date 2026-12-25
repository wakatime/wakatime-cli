package deps

import (
	"context"
	"fmt"
	"runtime/debug"

	"github.com/wakatime/wakatime-cli/pkg/heartbeat"
	"github.com/wakatime/wakatime-cli/pkg/log"
	"github.com/wakatime/wakatime-cli/pkg/regex"
)

const (
	// maxDependencyLength defines the maximum allowed length of a dependency.
	// Any dependency exceeding this length will be discarded.
	maxDependencyLength = 200
	// maxDependenciesCount defines the maximum number of single items to be sent.
	maxDependenciesCount = 1000
)

// Config contains configurations for dependency scanning.
type Config struct {
	// FilePatterns will be matched against a file entities name and if matching, will skip
	// dependency scanning.
	FilePatterns []regex.Regex
	// Cache is optional and shares detected dependencies between heartbeats.
	Cache Cache
}

// Cache keeps the dependencies already detected for a file. Tokenizing a file is
// expensive and many heartbeats usually belong to the same file. It should not
// outlive a single run and is not safe for concurrent use.
type Cache map[cacheKey][]string

type cacheKey struct {
	filepath string
	language heartbeat.Language
}

// DependencyParser is a dependency parser for a programming language.
type DependencyParser interface {
	Parse(ctx context.Context, filepath string) ([]string, error)
}

// WithDetection initializes and returns a heartbeat handle option, which
// can be used in a heartbeat processing pipeline to detect dependencies
// inside the entity file of heartbeats of type FileType. Will prioritize
// local file if available.
func WithDetection(c Config) heartbeat.HandleOption {
	return func(next heartbeat.Handle) heartbeat.Handle {
		return func(ctx context.Context, hh []heartbeat.Heartbeat) ([]heartbeat.Result, error) {
			logger := log.Extract(ctx)
			// logger.Debugln("execute dependency detection")

			for n, h := range hh {
				if h.EntityType != heartbeat.FileType {
					continue
				}

				if h.IsUnsavedEntity {
					continue
				}

				if h.Language == nil {
					continue
				}

				if heartbeat.ShouldSanitize(ctx, heartbeat.SanitizeCheck{
					Entity:              h.Entity,
					ProjectPath:         h.ProjectPath,
					ProjectPathOverride: h.ProjectPathOverride,
					Patterns:            c.FilePatterns,
				}) {
					continue
				}

				filepath := h.Entity

				if h.LocalFile != "" {
					filepath = h.LocalFile
				}

				language, ok := heartbeat.ParseLanguage(*h.Language)
				if !ok {
					logger.Debugf("error parsing language of string %q", *h.Language)
				}

				dependencies, err := c.Cache.detect(ctx, filepath, language)
				if err != nil {
					logger.Debugf("error detecting dependencies: %s", err)
					continue
				}

				hh[n].Dependencies = dependencies
			}

			return next(ctx, hh)
		}
	}
}

// detect returns the cached dependencies of a file or detects them. Errors are
// not cached. A nil cache always detects.
func (c Cache) detect(ctx context.Context, filepath string, language heartbeat.Language) ([]string, error) {
	key := cacheKey{filepath: filepath, language: language}
	if dependencies, ok := c[key]; ok {
		return dependencies, nil
	}

	dependencies, err := Detect(ctx, filepath, language)
	if err != nil {
		return nil, err
	}

	if c != nil {
		c[key] = dependencies
	}

	return dependencies, nil
}

// Detect parses the dependencies from a heartbeat file of a specific language.
func Detect(ctx context.Context, filepath string, language heartbeat.Language) ([]string, error) {
	var parser DependencyParser

	switch language { // nolint:exhaustive
	case heartbeat.LanguageC:
		parser = &ParserC{}
	case heartbeat.LanguageCPP:
		parser = &ParserCPP{}
	case heartbeat.LanguageCSharp:
		parser = &ParserCSharp{}
	case heartbeat.LanguageElm:
		parser = &ParserElm{}
	case heartbeat.LanguageGo:
		parser = &ParserGo{}
	case heartbeat.LanguageHaskell:
		parser = &ParserHaskell{}
	case heartbeat.LanguageHaxe:
		parser = &ParserHaxe{}
	case heartbeat.LanguageHTML:
		parser = &ParserHTML{}
	case heartbeat.LanguageJava:
		parser = &ParserJava{}
	case heartbeat.LanguageJavaScript, heartbeat.LanguageTypeScript, heartbeat.LanguageJSX, heartbeat.LanguageTSX:
		parser = &ParserJavaScript{}
	case heartbeat.LanguageJSON:
		parser = &ParserJSON{}
	case heartbeat.LanguageKotlin:
		parser = &ParserKotlin{}
	case heartbeat.LanguageObjectiveC:
		parser = &ParserObjectiveC{}
	case heartbeat.LanguagePHP:
		parser = &ParserPHP{}
	case heartbeat.LanguagePython:
		parser = &ParserPython{}
	case heartbeat.LanguageRust:
		parser = &ParserRust{}
	case heartbeat.LanguageScala:
		parser = &ParserScala{}
	case heartbeat.LanguageSwift:
		parser = &ParserSwift{}
	case heartbeat.LanguageVBNet:
		parser = &ParserVbNet{}
	default:
		parser = &ParserUnknown{}
	}

	deps, err := parseDependencies(ctx, parser, filepath)
	if err != nil {
		return nil, fmt.Errorf("failed to parse dependencies: %s", err)
	}

	return filterDependencies(ctx, deps), nil
}

func parseDependencies(ctx context.Context, parser DependencyParser, filepath string) (deps []string, err error) {
	defer func() {
		if r := recover(); r != nil {
			log.Extract(ctx).Errorf("panicked: %v. Stack: %s", r, string(debug.Stack()))

			err = fmt.Errorf("panicked: %v", r)
		}
	}()

	return parser.Parse(ctx, filepath)
}

func filterDependencies(ctx context.Context, deps []string) []string {
	var (
		results []string
		unique  = make(map[string]struct{})
	)

	logger := log.Extract(ctx)

	for _, d := range deps {
		// filter max size
		if len(results) >= maxDependenciesCount {
			logger.Debugf("max size of %d dependencies reached", maxDependenciesCount)
			break
		}

		// filter duplicate
		if _, ok := unique[d]; ok {
			continue
		}

		// filter dependencies off size
		if d == "" || len(d) > maxDependencyLength {
			logger.Debugf(
				"dependency won't be sent because it's either empty or greater than %d characters: %s",
				maxDependencyLength,
				d,
			)

			continue
		}

		unique[d] = struct{}{}

		results = append(results, d)
	}

	return results
}
