package datadir

import "fmt"

// Release is what a published release wrote into each store and the schema version
// of each index it reads, so an operator can name the release to go back to and not
// a format or a version number.
type Release struct {
	Name    string
	Formats map[Store]int
	// Indexes is the newest schema version of each index the release knows. An index
	// it does not list, or lists at 0, is one it never reads.
	Indexes map[Index]int
}

// Index is a database the server keeps beside its stores, which a newer release may
// have taken to a schema an older one refuses.
type Index string

const (
	UsageIndex Index = "usage"
	TaskIndex  Index = "tasks"
)

// Releases is every published release, oldest first. Each adds itself here before
// it is tagged, since the upgrade check rolls back to the last two by name.
var Releases = []Release{
	{Name: "v0.1.0-rc.2", Formats: map[Store]int{
		Tasks: 1, Sessions: 1, Setups: 1, Comparisons: 1, Changes: 1, Tokens: 1, Retention: 1, Integrations: 1, Presets: 1, Crew: 1,
	}, Indexes: map[Index]int{UsageIndex: 2}},
	{Name: "v0.1.0", Formats: map[Store]int{
		Tasks: 1, Sessions: 1, Setups: 1, Comparisons: 1, Changes: 1, Tokens: 1, Retention: 1, Integrations: 1, Presets: 1, Crew: 1,
	}, Indexes: map[Index]int{UsageIndex: 2, TaskIndex: 4}},
	{Name: "v0.1.1", Formats: map[Store]int{
		Tasks: 1, Sessions: 1, Setups: 1, Comparisons: 1, Changes: 1, Tokens: 1, Retention: 1, Integrations: 1, Presets: 1, Crew: 1,
	}, Indexes: map[Index]int{UsageIndex: 2, TaskIndex: 4}},
}

// FormatsOf is what a named release wrote.
func FormatsOf(name string) (map[Store]int, error) {
	release, err := Named(name)
	return release.Formats, err
}

// Named is the published release of that name.
func Named(name string) (Release, error) {
	for _, release := range Releases {
		if release.Name == name {
			return release, nil
		}
	}
	var names []string
	for _, release := range Releases {
		names = append(names, release.Name)
	}
	return Release{}, fmt.Errorf("%q is not a release this one knows the formats of: %v", name, names)
}
