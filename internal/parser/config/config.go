package config

import (
	"os"

	"github.com/jrcichra/wfh-organist/internal/common"
	"gopkg.in/yaml.v3"
)

type Stop struct {
	Name  string `yaml:"name" json:"name"`
	Code  string `yaml:"code" json:"code"`
	Group string `yaml:"group" json:"group"`
}

type Config struct {
	Stops []Stop `yaml:"stops" json:"stops"`
}

func (c *Config) Read(profile string) {
	data, err := os.ReadFile(profile + "/stops.yaml")
	common.Must(err)

	// walk the YAML nodes by hand: unmarshalling the groups into a Go map
	// would randomize their order on every read, and the GUI shows the
	// stops in file order
	var node yaml.Node
	common.Must(yaml.Unmarshal(data, &node))
	if len(node.Content) == 0 {
		return
	}
	root := node.Content[0]
	for i := 0; i+1 < len(root.Content); i += 2 {
		if root.Content[i].Value != "stops" {
			continue
		}
		// each entry is a single-key mapping: group name -> list of stops
		for _, groupNode := range root.Content[i+1].Content {
			for j := 0; j+1 < len(groupNode.Content); j += 2 {
				groupName := groupNode.Content[j].Value
				var stops []Stop
				common.Must(groupNode.Content[j+1].Decode(&stops))
				for _, stop := range stops {
					c.Stops = append(c.Stops, Stop{Name: stop.Name, Code: stop.Code, Group: groupName})
				}
			}
		}
	}
}
