package catalog

import (
	"bytes"
	"strings"

	"github.com/stubbedev/zsh-fzf-artisan/internal/console"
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
	numSets
)

var tags = [numSets]string{
	Models: "model", Seeders: "seeder", Providers: "provider", ConfigKeys: "configkey",
	QueueConnections: "qconn", DatabaseConnections: "dbconn", Stores: "store", Disks: "disk",
	Guards: "guard", Tests: "test", Migrations: "migration", Environments: "env", Events: "event",
	Tables: "table", Suites: "suite", Groups: "group", RouteNames: "route", Queues: "queue",
	RouteURIs: "uri", PublishTags: "publishtag", FrameworkConfigs: "frameworkconfig",
	PasswordBrokers: "broker", HTTPMethods: "httpmethod", Shells: "shell",
	DescriptorFormats: "format",
}

func setOfTag(tag string) (Set, bool) {
	for s := range numSets {
		if tags[s] == tag {
			return s, true
		}
	}
	return 0, false
}

var httpMethods = []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS", "HEAD"}

const (
	cmdDBSeed       = "db:seed"
	cmdDB           = "db"
	cmdDBPrefix     = "db:"
	cmdVendorPub    = "vendor:publish"
	cmdConfigShow   = "config:show"
	cmdConfigPub    = "config:publish"
	cmdTest         = "test"
	cmdMigrate      = "migrate"
	cmdRouteList    = "route:list"
	cmdMakeListener = "make:listener"
	cmdEventList    = "event:list"
	cmdMakeCtrl     = "make:controller"
	cmdAuthResets   = "auth:clear-resets"
	cmdQueueMonitor = "queue:monitor"
	cmdCompletion   = "completion"

	wordSeparator = "-"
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

var suffixNouns = map[string]bool{
	"disk": true, "guard": true, "store": true, "queue": true, "queues": true, "connection": true,
	"database": true, "table": true, "model": true, "seeder": true,
}

func forName(command string, ref console.Ref) (Set, bool) {
	option := ref.Kind == console.KindOption
	switch ref.Name {
	case "model":
		return Models, true
	case "parent":
		return Models, command == cmdMakeCtrl
	case "class":
		return Seeders, command == cmdDBSeed
	case "seeder":
		return Seeders, true
	case "provider":
		return Providers, command == cmdVendorPub
	case "tag":
		return PublishTags, command == cmdVendorPub
	case "connection":
		if command == cmdDB || strings.HasPrefix(command, cmdDBPrefix) {
			return DatabaseConnections, true
		}
		return QueueConnections, true
	case "database", "databases":
		return DatabaseConnections, option
	case "store":
		return Stores, true
	case "disk":
		return Disks, true
	case "guard":
		return Guards, true
	case "config":
		return ConfigKeys, command == cmdConfigShow
	case "filter":
		return Tests, command == cmdTest
	case "path", "except-path":
		if command == cmdRouteList {
			return RouteURIs, true
		}
		return Migrations, ref.Name == "path" && strings.HasPrefix(command, cmdMigrate)
	case "method":
		return HTTPMethods, command == cmdRouteList
	case "env":
		return Environments, true
	case "event":
		return Events, command == cmdMakeListener || command == cmdEventList
	case "table":
		return Tables, true
	case "testsuite":
		return Suites, true
	case "group", "exclude-group":
		return Groups, command == cmdTest
	case "name":
		switch command {
		case cmdRouteList:
			return RouteNames, true
		case cmdConfigPub:
			return FrameworkConfigs, true
		case cmdAuthResets:
			return PasswordBrokers, true
		}
	case "queue":
		return Queues, true
	case "queues":
		return Queues, command == cmdQueueMonitor
	case "shell":
		return Shells, command == cmdCompletion
	case "format":
		return DescriptorFormats, command == console.HelpCommand || command == console.ListCommand
	}
	return 0, false
}

type Catalog [numSets][]string

const (
	header    = "# catalog\n"
	separator = "\t"
	newline   = "\n"
)

func (c *Catalog) Encode() []byte {
	var b strings.Builder
	b.WriteString(header)
	for s := range numSets {
		for _, v := range c[s] {
			if strings.ContainsAny(v, "\t\n\r") || v == "" {
				continue
			}
			b.WriteString(tags[s])
			b.WriteString(separator)
			b.WriteString(v)
			b.WriteString(newline)
		}
	}
	return []byte(b.String())
}

func Values(data []byte, s Set) []string {
	prefix := []byte(tags[s] + separator)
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
	out := make([]string, 0, strings.Count(block, newline))
	for line := range strings.SplitSeq(strings.TrimSuffix(block, newline), newline) {
		out = append(out, line[len(prefix):])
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
