package content

import (
	"errors"

	"gopkg.in/yaml.v3"
)

type Phrase struct {
	Text     string `yaml:"text"`
	Action   bool   `yaml:"action"`
	Hidden   bool   `yaml:"hidden"`
	Money    bool   `yaml:"money"`
	GetPrice bool   `yaml:"get_price"`
	SetPrice bool   `yaml:"set_price"`
}

type Phrases struct {
	Owner  []*Phrase `yaml:"owner"`
	Client []*Phrase `yaml:"client"`

	hiddenCount int
}

func (p *Phrases) Count(withHidden bool) int {
	if withHidden {
		return len(p.Owner)
	}
	return len(p.Owner) - p.hiddenCount
}

func NewPhrases(phrasesFileData []byte) (*Phrases, error) {
	var data Phrases

	if err := yaml.Unmarshal(phrasesFileData, &data); err != nil {
		return nil, err
	}

	var hOwner, hClient int
	for _, p := range data.Owner {
		if p.Hidden {
			hOwner++
		}
	}
	for _, p := range data.Client {
		if p.Hidden {
			hClient++
		}
	}
	if hOwner != hClient {
		return nil, errors.New("need same count hidden phrases")
	}

	data.hiddenCount = hOwner

	return &data, nil
}
