package protocol

const BackupChunkSize = 512 << 10
const MaxBackupBytes = 8 << 30

type BackupChunk struct {
	PostgresID, RedisID, ModelID               string
	Instance, Snapshot, Transfer, Name, Digest string
	Port                                       int
	Offset                                     int64
	Data                                       []byte
}

type RecoveryRequest struct {
	PostgresID, RedisID, ModelID                    string
	Boot, Auto, Once                                bool
	Revision, Approval                              string
	Instance, Action, Password, Recipient, Name, At string
	Keep, Hours, Port                               int
	Kit                                             bool
}
