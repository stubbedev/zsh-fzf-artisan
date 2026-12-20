package catalog

import (
	"bytes"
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

func setOfTag(tag string) (Set, bool) {
	for s := range numSets {
		if s.tag() == tag {
			return s, true
		}
	}
	return 0, false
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
	header    = "# catalog\n"
	separator = string(rune(snapshot.FieldSeparator))
	newline   = string(rune(snapshot.RecordSeparator))
)

func (c *Catalog) Encode() []byte {
	var b strings.Builder
	size := len(header)
	for s := range numSets {
		for _, v := range c[s] {
			size += len(s.tag()) + len(v.Value) + len(v.Description) + 3
		}
	}
	b.Grow(size)
	b.WriteString(header)
	for s := range numSets {
		for _, v := range c[s] {
			if strings.ContainsAny(v.Value, snapshot.FieldBreaks) || v.Value == token.TextNone {
				continue
			}
			b.WriteString(s.tag())
			b.WriteString(separator)
			b.WriteString(v.Value)
			if v.Description != token.TextNone && !strings.ContainsAny(v.Description, snapshot.FieldBreaks) {
				b.WriteString(separator)
				b.WriteString(v.Description)
			}
			b.WriteString(newline)
		}
	}
	return []byte(b.String())
}

func Values(data []byte, s Set) []complete.Candidate {
	prefix := []byte(s.tag() + separator)
	start := 0
	for {
		i := bytes.Index(data[start:], prefix)
		if i < 0 {
			return nil
		}
		start += i
		if start == 0 || data[start-1] == newline[0] {
			break
		}
		start++
	}
	end := start
	for end < len(data) && bytes.HasPrefix(data[end:], prefix) {
		next := bytes.IndexByte(data[end:], newline[0])
		if next < 0 {
			end = len(data)
			break
		}
		end += next + 1
	}
	block := string(data[start:end])
	out := make([]complete.Candidate, 0, strings.Count(block, newline))
	for line := range strings.SplitSeq(strings.TrimSuffix(block, newline), newline) {
		value, description, _ := strings.Cut(line[len(prefix):], separator)
		out = append(out, complete.Candidate{Value: value, Description: description})
	}
	return out
}

func Counts(data []byte) map[string]int {
	counts := map[string]int{}
	for len(data) > 0 {
		line, rest, _ := bytes.Cut(data, []byte(newline))
		data = rest
		tag, _, ok := bytes.Cut(line, []byte(separator))
		if _, known := setOfTag(string(tag)); ok && known {
			counts[string(tag)]++
		}
	}
	return counts
}
