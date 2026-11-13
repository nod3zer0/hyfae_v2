package sql

import (
	"context"
	"database/sql"
	"errors"

	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql/db"
)

type sqlP2PRepo struct {
	q *db.Queries
}

// notFound maps the :one queries' miss sentinel so call sites can gate
// on repository.ErrNotFound instead of importing database/sql.
func notFound(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return repository.ErrNotFound
	}
	return err
}

// asInt64 unwraps sqlc's interface{} for integer aggregates
// (COALESCE(SUM(...)) yields an unknown-typed value at codegen).
func asInt64(v interface{}) int64 {
	switch n := v.(type) {
	case int64:
		return n
	case int32:
		return int64(n)
	case float64:
		return int64(n)
	default:
		return 0
	}
}

func (r *sqlP2PRepo) PutBlock(ctx context.Context, block repository.P2PBlock) error {
	pinned := int64(0)
	if block.Pinned {
		pinned = 1
	}
	return r.q.UpsertP2PBlock(ctx, db.UpsertP2PBlockParams{
		Cid:        block.CID,
		Sha256Hash: block.SHA256,
		DataPath:   block.DataPath,
		SizeBytes:  block.Size,
		Pinned:     pinned,
	})
}

func (r *sqlP2PRepo) GetBlock(ctx context.Context, cid string) (repository.P2PBlock, error) {
	row, err := r.q.GetP2PBlock(ctx, cid)
	if err != nil {
		return repository.P2PBlock{}, notFound(err)
	}
	return blockFromRow(row), nil
}

func (r *sqlP2PRepo) GetBlockBySHA256(ctx context.Context, sha256 string) (repository.P2PBlock, error) {
	row, err := r.q.GetP2PBlockBySHA256(ctx, sha256)
	if err != nil {
		return repository.P2PBlock{}, notFound(err)
	}
	return blockFromRow(row), nil
}

func (r *sqlP2PRepo) DeleteBlock(ctx context.Context, cid string) error {
	return r.q.DeleteP2PBlock(ctx, cid)
}

func (r *sqlP2PRepo) CountBlocks(ctx context.Context) (int64, error) {
	return r.q.CountP2PBlocks(ctx)
}

func (r *sqlP2PRepo) ListBlocksPage(ctx context.Context, limit, offset int64) ([]repository.P2PBlock, error) {
	rows, err := r.q.ListP2PBlocksPage(ctx, db.ListP2PBlocksPageParams{Limit: limit, Offset: offset})
	if err != nil {
		return nil, err
	}
	out := make([]repository.P2PBlock, len(rows))
	for i, row := range rows {
		out[i] = blockFromRow(row)
	}
	return out, nil
}

func (r *sqlP2PRepo) ListCachedBlocks(ctx context.Context, limit int64) ([]repository.P2PBlock, error) {
	rows, err := r.q.ListCachedBlocks(ctx, limit)
	if err != nil {
		return nil, err
	}
	out := make([]repository.P2PBlock, len(rows))
	for i, row := range rows {
		out[i] = blockFromRow(row)
	}
	return out, nil
}

func (r *sqlP2PRepo) GetIdentity(ctx context.Context) (repository.P2PIdentity, error) {
	row, err := r.q.GetP2PIdentity(ctx)
	if err != nil {
		return repository.P2PIdentity{}, notFound(err)
	}
	return repository.P2PIdentity{
		PeerID:        row.PeerID,
		PrivateKey:    row.PrivateKey,
		YggPrivateKey: row.YggPrivateKey,
	}, nil
}

func (r *sqlP2PRepo) SaveIdentity(ctx context.Context, identity repository.P2PIdentity) error {
	// The COALESCE on conflict is the stored-ygg-key protection: a save
	// that doesn't know the ygg key (nil) must not wipe one that was.
	return r.q.UpsertP2PIdentity(ctx, db.UpsertP2PIdentityParams{
		PeerID:        identity.PeerID,
		PrivateKey:    identity.PrivateKey,
		YggPrivateKey: identity.YggPrivateKey,
	})
}

func (r *sqlP2PRepo) SavePeer(ctx context.Context, peer repository.P2PPeer) error {
	return r.q.UpsertP2PPeer(ctx, db.UpsertP2PPeerParams{
		PeerID:      peer.PeerID,
		NostrPub:    peer.NostrPub,
		Multiaddr:   peer.Multiaddr,
		HttpGateway: peer.HTTPGateway,
		Role:        peer.Role,
	})
}

func (r *sqlP2PRepo) GetPeer(ctx context.Context, peerID string) (repository.P2PPeer, error) {
	row, err := r.q.GetP2PPeer(ctx, peerID)
	if err != nil {
		return repository.P2PPeer{}, notFound(err)
	}
	return peerFromRow(row), nil
}

func (r *sqlP2PRepo) ListPeers(ctx context.Context, limit int64) ([]repository.P2PPeer, error) {
	rows, err := r.q.ListP2PPeers(ctx, limit)
	if err != nil {
		return nil, err
	}
	out := make([]repository.P2PPeer, len(rows))
	for i, row := range rows {
		out[i] = peerFromRow(row)
	}
	return out, nil
}

func (r *sqlP2PRepo) SaveSeeder(ctx context.Context, seeder repository.P2PSeeder) error {
	return r.q.UpsertP2PSeeder(ctx, db.UpsertP2PSeederParams{
		Cid:         seeder.CID,
		PeerID:      seeder.PeerID,
		HttpGateway: seeder.HTTPGateway,
		AnnouncedAt: seeder.AnnouncedAt,
		ExpiresAt:   seeder.ExpiresAt,
	})
}

func (r *sqlP2PRepo) GetSeedersForCID(ctx context.Context, cid string) ([]repository.P2PSeeder, error) {
	rows, err := r.q.GetSeedersForCID(ctx, cid)
	if err != nil {
		return nil, err
	}
	out := make([]repository.P2PSeeder, len(rows))
	for i, row := range rows {
		out[i] = repository.P2PSeeder{
			CID:         row.Cid,
			PeerID:      row.PeerID,
			HTTPGateway: row.HttpGateway,
			AnnouncedAt: row.AnnouncedAt,
			ExpiresAt:   row.ExpiresAt,
		}
	}
	return out, nil
}

func (r *sqlP2PRepo) DeleteExpiredSeeders(ctx context.Context) error {
	return r.q.DeleteExpiredSeeders(ctx)
}

func (r *sqlP2PRepo) ListLedgers(ctx context.Context, limit int64) ([]repository.P2PLedger, error) {
	rows, err := r.q.ListP2PLedgers(ctx, limit)
	if err != nil {
		return nil, err
	}
	out := make([]repository.P2PLedger, len(rows))
	for i, row := range rows {
		out[i] = repository.P2PLedger{
			PeerID:         row.PeerID,
			BytesSent:      row.BytesSent,
			BytesReceived:  row.BytesReceived,
			BlocksSent:     row.BlocksSent,
			BlocksReceived: row.BlocksReceived,
			LastExchange:   row.LastExchange,
		}
	}
	return out, nil
}

func (r *sqlP2PRepo) GetLedgerSummary(ctx context.Context) (repository.P2PLedgerSummary, error) {
	row, err := r.q.GetP2PLedgerSummary(ctx)
	if err != nil {
		return repository.P2PLedgerSummary{}, err
	}
	return repository.P2PLedgerSummary{
		TotalBytesSent:      asInt64(row.TotalBytesSent),
		TotalBytesReceived:  asInt64(row.TotalBytesReceived),
		TotalBlocksSent:     asInt64(row.TotalBlocksSent),
		TotalBlocksReceived: asInt64(row.TotalBlocksReceived),
		PeerCount:           row.PeerCount,
	}, nil
}

func (r *sqlP2PRepo) SaveAttestation(ctx context.Context, att repository.P2PAttestation) error {
	return r.q.UpsertP2PReputation(ctx, db.UpsertP2PReputationParams{
		SubjectPub:     att.SubjectPub,
		AttesterPub:    att.AttesterPub,
		BytesReceived:  att.BytesReceived,
		BlocksReceived: att.BlocksReceived,
		EventID:        att.EventID,
		UpdatedAt:      att.UpdatedAt,
	})
}

func (r *sqlP2PRepo) ListReputation(ctx context.Context, limit int64) ([]repository.P2PReputation, error) {
	rows, err := r.q.ListP2PReputation(ctx, limit)
	if err != nil {
		return nil, err
	}
	out := make([]repository.P2PReputation, len(rows))
	for i, row := range rows {
		out[i] = repository.P2PReputation{
			NostrPub:     row.NostrPub,
			BytesServed:  asInt64(row.BytesServed),
			BlocksServed: asInt64(row.BlocksServed),
			Attesters:    row.Attesters,
		}
	}
	return out, nil
}

func (r *sqlP2PRepo) SaveRoute(ctx context.Context, route repository.P2PRoute) error {
	return r.q.UpsertP2PRoute(ctx, db.UpsertP2PRouteParams{
		Sha256Hash: route.SHA256,
		PeerPub:    route.PeerPub,
		Source:     route.Source,
		Confidence: route.Confidence,
		ExpiresAt:  route.ExpiresAt,
	})
}

func (r *sqlP2PRepo) GetRoutesForBlock(ctx context.Context, sha256 string) ([]repository.P2PRouteHit, error) {
	rows, err := r.q.GetRoutesForBlock(ctx, sha256)
	if err != nil {
		return nil, err
	}
	out := make([]repository.P2PRouteHit, len(rows))
	for i, row := range rows {
		out[i] = repository.P2PRouteHit{
			SHA256:          row.Sha256Hash,
			PeerPub:         row.PeerPub,
			Source:          row.Source,
			Confidence:      row.Confidence,
			AddrPeerID:      row.AddrPeerID,
			AddrMultiaddrs:  row.AddrMultiaddrs,
			AddrHTTPGateway: row.AddrHttpGateway,
			AddrYggAddr:     row.AddrYggAddr,
		}
	}
	return out, nil
}

func (r *sqlP2PRepo) DeleteExpiredRoutes(ctx context.Context) error {
	return r.q.DeleteExpiredRoutes(ctx)
}

func (r *sqlP2PRepo) CountRoutes(ctx context.Context) (int64, error) {
	return r.q.CountRoutes(ctx)
}

func (r *sqlP2PRepo) ListLocalRoutes(ctx context.Context, peerPub string, limit int64) ([]string, error) {
	return r.q.ListLocalRoutes(ctx, db.ListLocalRoutesParams{PeerPub: peerPub, Limit: limit})
}

func (r *sqlP2PRepo) SavePeerAddr(ctx context.Context, addr repository.P2PPeerAddr) error {
	return r.q.UpsertPeerAddr(ctx, db.UpsertPeerAddrParams{
		NostrPub:    addr.NostrPub,
		PeerID:      addr.PeerID,
		Multiaddrs:  addr.Multiaddrs,
		HttpGateway: addr.HTTPGateway,
		YggAddr:     addr.YggAddr,
		ExpiresAt:   addr.ExpiresAt,
	})
}

func (r *sqlP2PRepo) GetPeerAddr(ctx context.Context, nostrPub string) (repository.P2PPeerAddr, error) {
	row, err := r.q.GetPeerAddr(ctx, nostrPub)
	if err != nil {
		return repository.P2PPeerAddr{}, notFound(err)
	}
	return peerAddrFromRow(row), nil
}

func (r *sqlP2PRepo) GetPeerAddrIfOnline(ctx context.Context, nostrPub string) (repository.P2PPeerAddr, error) {
	row, err := r.q.GetPeerAddrIfOnline(ctx, nostrPub)
	if err != nil {
		return repository.P2PPeerAddr{}, notFound(err)
	}
	return peerAddrFromRow(row), nil
}

func (r *sqlP2PRepo) ListPeerAddrsLive(ctx context.Context) ([]repository.P2PPeerAddr, error) {
	rows, err := r.q.ListPeerAddrsLive(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]repository.P2PPeerAddr, len(rows))
	for i, row := range rows {
		out[i] = peerAddrFromRow(row)
	}
	return out, nil
}

func (r *sqlP2PRepo) DeleteExpiredPeerAddrs(ctx context.Context) error {
	return r.q.DeleteExpiredPeerAddrs(ctx)
}

func blockFromRow(row db.P2pBlock) repository.P2PBlock {
	return repository.P2PBlock{
		CID:       row.Cid,
		SHA256:    row.Sha256Hash,
		DataPath:  row.DataPath,
		Size:      row.SizeBytes,
		Pinned:    row.Pinned != 0,
		CreatedAt: row.CreatedAt,
	}
}

func peerFromRow(row db.P2pPeer) repository.P2PPeer {
	return repository.P2PPeer{
		PeerID:      row.PeerID,
		NostrPub:    row.NostrPub,
		Multiaddr:   row.Multiaddr,
		HTTPGateway: row.HttpGateway,
		Role:        row.Role,
		LastSeen:    row.LastSeen,
		CreatedAt:   row.CreatedAt,
	}
}

func peerAddrFromRow(row db.P2pPeerAddr) repository.P2PPeerAddr {
	return repository.P2PPeerAddr{
		NostrPub:    row.NostrPub,
		PeerID:      row.PeerID,
		Multiaddrs:  row.Multiaddrs,
		HTTPGateway: row.HttpGateway,
		YggAddr:     row.YggAddr,
		UpdatedAt:   row.UpdatedAt,
		ExpiresAt:   row.ExpiresAt,
	}
}
