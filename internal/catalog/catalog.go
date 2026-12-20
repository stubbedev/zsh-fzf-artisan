package catalog

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"

	"github.com/stubbedev/phpkit/token"

	"github.com/stubbedev/zsh-fzf-artisan/internal/complete"
	"github.com/stubbedev/zsh-fzf-artisan/internal/console"
	"github.com/stubbedev/zsh-fzf-artisan/internal/snapshot"
)

type Set uint8

const (
	Models Set = iota
	Seeders
	Providers
	ConfigKeys
	QueueConnections
	DatabaseConnections
	Stores
	Disks
	Guards
	Tests
	Migrations
	Environments
	Events
	Tables
	Suites
	Groups
	RouteNames
	Queues
	RouteURIs
	PublishTags
	FrameworkConfigs
	PasswordBrokers
	HTTPMethods
	Shells
	DescriptorFormats
	TestOptions
	firstSuggestion
)

const numSets = firstSuggestion + Set(len(nameSuggestions))

const (
	tagModels              = "model"
	tagSeeders             = "seeder"
	tagProviders           = "provider"
	tagConfigKeys          = "configkey"
	tagQueueConnections    = "qconn"
	tagDatabaseConnections = "dbconn"
	tagStores              = "store"
	tagDisks               = "disk"
	tagGuards              = "guard"
	tagTests               = "test"
	tagMigrations          = "migration"
	tagEnvironments        = "env"
	tagEvents              = "event"
	tagTables              = "table"
	tagSuites              = "suite"
	tagGroups              = "group"
	tagRouteNames          = "route"
	tagQueues              = "queue"
	tagRouteURIs           = "uri"
	tagPublishTags         = "publishtag"
	tagFrameworkConfigs    = "frameworkconfig"
	tagPasswordBrokers     = "broker"
	tagHTTPMethods         = "httpmethod"
	tagShells              = "shell"
	tagDescriptorFormats   = "format"
	tagTestOptions         = "testoption"
)

var tags = [firstSuggestion]string{
	Models: tagModels, Seeders: tagSeeders, Providers: tagProviders, ConfigKeys: tagConfigKeys,
	QueueConnections: tagQueueConnections, DatabaseConnections: tagDatabaseConnections, Stores: tagStores, Disks: tagDisks,
	Guards: tagGuards, Tests: tagTests, Migrations: tagMigrations, Environments: tagEnvironments, Events: tagEvents,
	Tables: tagTables, Suites: tagSuites, Groups: tagGroups, RouteNames: tagRouteNames, Queues: tagQueues,
	RouteURIs: tagRouteURIs, PublishTags: tagPublishTags, FrameworkConfigs: tagFrameworkConfigs,
	PasswordBrokers: tagPasswordBrokers, HTTPMethods: tagHTTPMethods, Shells: tagShells,
	DescriptorFormats: tagDescriptorFormats, TestOptions: tagTestOptions,
}

func (s Set) tag() string {
	if s >= firstSuggestion {
		return s.suggestion().command
	}
	return tags[s]
}

const (
	methodGet     = "GET"
	methodPost    = "POST"
	methodPut     = "PUT"
	methodPatch   = "PATCH"
	methodDelete  = "DELETE"
	methodOptions = "OPTIONS"
	methodHead    = "HEAD"
)

var httpMethods = []string{methodGet, methodPost, methodPut, methodPatch, methodDelete, methodOptions, methodHead}

const (
	cmdDBSeed       = "db:seed"
	cmdDB           = "db"
	cmdDBPrefix     = "db:"
	cmdVendorPub    = "vendor:publish"
	cmdConfigShow   = "config:show"
	cmdConfigPub    = "config:publish"
	cmdMigrate      = "migrate"
	cmdRouteList    = "route:list"
	cmdMakeListener = "make:listener"
	cmdEventList    = "event:list"
	cmdMakeCtrl     = "make:controller"
	cmdAuthResets   = "auth:clear-resets"
	cmdQueueMonitor = "queue:monitor"
	cmdCompletion   = "completion"

	wordSeparator = "-"
	textSpace     = string(rune(token.CharSpace))
	listSeparator = string(rune(token.CharComma)) + textSpace

	refModel      = "model"
	refParent     = "parent"
	refClass      = "class"
	refSeeder     = "seeder"
	refProvider   = "provider"
	refTag        = "tag"
	refConnection = "connection"
	refDatabase   = "database"
	refDatabases  = "databases"
	refStore      = "store"
	refDisk       = "disk"
	refGuard      = "guard"
	refConfig     = "config"
	refPath       = "path"
	refExceptPath = "except-path"
	refMethod     = "method"
	refEvent      = "event"
	refTable      = "table"
	refName       = "name"
	refQueue      = "queue"
	refQueues     = "queues"
	refShell      = "shell"
	refFormat     = "format"

	refExcludeTestsuite = "exclude-testsuite"
	refExcludeFilter    = "exclude-filter"
)

func For(command string, ref console.Ref) (Set, bool) {
	if s, ok := forName(command, ref); ok {
		return s, true
	}
	if _, last, ok := strings.CutLast(ref.Name, wordSeparator); ok && suffixNouns[last] {
		return forName(command, console.Ref{Kind: ref.Kind, Name: last})
	}
	return 0, false
}

func ReadsTests(command string) bool { return command == console.TestCommand }

var suffixNouns = map[string]bool{
	refDisk: true, refGuard: true, refStore: true, refQueue: true, refQueues: true, refConnection: true,
	refDatabase: true, refTable: true, refModel: true, refSeeder: true,
}

func forName(command string, ref console.Ref) (Set, bool) {
	option := ref.Kind == console.KindOption
	switch ref.Name {
	case refModel:
		return Models, true
	case refParent:
		return Models, command == cmdMakeCtrl
	case refClass:
		return Seeders, command == cmdDBSeed
	case refSeeder:
		return Seeders, true
	case refProvider:
		return Providers, command == cmdVendorPub
	case refTag:
		return PublishTags, command == cmdVendorPub
	case refConnection:
		if command == cmdDB || strings.HasPrefix(command, cmdDBPrefix) {
			return DatabaseConnections, true
		}
		return QueueConnections, true
	case refDatabase, refDatabases:
		return DatabaseConnections, option
	case refStore:
		return Stores, true
	case refDisk:
		return Disks, true
	case refGuard:
		return Guards, true
	case refConfig:
		return ConfigKeys, command == cmdConfigShow
	case console.OptionFilter, refExcludeFilter:
		return Tests, ReadsTests(command)
	case refPath, refExceptPath:
		if command == cmdRouteList {
			return RouteURIs, true
		}
		return Migrations, ref.Name == refPath && strings.HasPrefix(command, cmdMigrate)
	case refMethod:
		return HTTPMethods, command == cmdRouteList
	case console.OptionEnv:
		return Environments, true
	case refEvent:
		return Events, command == cmdMakeListener || command == cmdEventList
	case refTable:
		return Tables, true
	case console.OptionTestsuite:
		return Suites, true
	case refExcludeTestsuite:
		return Suites, command == console.TestCommand
	case console.OptionGroup, console.OptionExcludeGroup:
		return Groups, ReadsTests(command)
	case refName:
		switch command {
		case cmdRouteList:
			return RouteNames, true
		case cmdConfigPub:
			return FrameworkConfigs, true
		case cmdAuthResets:
			return PasswordBrokers, true
		}
		return suggestionSet(command)
	case refQueue:
		return Queues, true
	case refQueues:
		return Queues, command == cmdQueueMonitor
	case refShell:
		return Shells, command == cmdCompletion
	case refFormat:
		return DescriptorFormats, command == console.HelpCommand || command == console.ListCommand
	}
	return 0, false
}

type Catalog [numSets][]complete.Candidate

const (
	headerMark = "# catalog"
	separator  = string(rune(snapshot.FieldSeparator))
	newline    = string(rune(snapshot.RecordSeparator))

	errIndex        = "reading the catalog index %q: %w"
	errIndexLengths = "reading the catalog index %q: %d section lengths, want %d"
	errIndexHeader  = "reading the catalog index: no line starting with %q"
	errIndexTotal   = "reading the catalog index %q: sections span %d bytes, the body has %d"
)

func (c *Catalog) Encode() []byte {
	var lengths [numSets]int
	size := 0
	for s := range numSets {
		for _, v := range c[s] {
			size += len(v.Value) + len(v.Description) + 2
		}
	}
	body := make([]byte, 0, size)
	for s := range numSets {
		start := len(body)
		for _, v := range c[s] {
			if strings.ContainsAny(v.Value, snapshot.FieldBreaks) || v.Value == token.TextNone {
				continue
			}
			body = append(body, v.Value...)
			if v.Description != token.TextNone && !strings.ContainsAny(v.Description, snapshot.FieldBreaks) {
				body = append(body, separator...)
				body = append(body, v.Description...)
			}
			body = append(body, newline...)
		}
		lengths[s] = len(body) - start
	}
	out := make([]byte, 0, len(headerMark)+len(lengths)*8+len(body))
	out = append(out, headerMark...)
	for _, n := range lengths {
		out = append(out, textSpace...)
		out = strconv.AppendInt(out, int64(n), 10)
	}
	out = append(out, newline...)
	return append(out, body...)
}

func sections(data []byte) ([numSets][]byte, error) {
	var out [numSets][]byte
	line, body, _ := bytes.Cut(data, []byte(newline))
	lengths, ok := bytes.CutPrefix(line, []byte(headerMark))
	if !ok {
		return out, fmt.Errorf(errIndexHeader, headerMark)
	}
	fields := bytes.Fields(lengths)
	if len(fields) != len(out) {
		return out, fmt.Errorf(errIndexLengths, line, len(fields), len(out))
	}
	total := 0
	for i, f := range fields {
		n, err := strconv.ParseUint(string(f), 10, 31)
		if err != nil {
			return out, fmt.Errorf(errIndex, line, err)
		}
		end := total + int(n)
		if end > len(body) {
			return out, fmt.Errorf(errIndexTotal, line, end, len(body))
		}
		out[i], total = body[total:end:end], end
	}
	if total != len(body) {
		return out, fmt.Errorf(errIndexTotal, line, total, len(body))
	}
	return out, nil
}

func Values(data []byte, s Set) ([]complete.Candidate, error) {
	all, err := sections(data)
	if err != nil || len(all[s]) == 0 {
		return nil, err
	}
	block := string(all[s])
	out := make([]complete.Candidate, 0, strings.Count(block, newline))
	for line := range strings.SplitSeq(strings.TrimSuffix(block, newline), newline) {
		value, description, _ := strings.Cut(line, separator)
		out = append(out, complete.Candidate{Value: value, Description: description})
	}
	return out, nil
}

func Counts(data []byte) (map[string]int, error) {
	all, err := sections(data)
	if err != nil {
		return nil, err
	}
	counts := map[string]int{}
	for s, section := range all {
		if n := bytes.Count(section, []byte(newline)); n > 0 {
			counts[Set(s).tag()] = n
		}
	}
	return counts, nil
}
