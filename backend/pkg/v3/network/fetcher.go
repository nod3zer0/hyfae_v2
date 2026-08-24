package network

import "nod3zer0/hyfae-v2/backend/pkg/v3/social"

type Fetcher struct {
	
}

func NewFetcher() *Fetcher {
	return &Fetcher{
	
	}
}

func (f *Fetcher) GetNotes(identity social.Node) ([]Note, error) {

	return nil, nil
}