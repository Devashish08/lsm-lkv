# Log-Structured Key-Value Store - Implementation Plan

## 🎯 Project Overview

Building a production-grade LSM-tree based key-value store from scratch in Go, incorporating advanced features including MVCC, distributed consensus, machine learning optimizations, and tiered storage.

### Learning Objectives
- Master systems programming (mmap, O_DIRECT, io_uring)
- Understand database internals (ACID, isolation levels, compaction)
- Implement distributed systems (Raft consensus, sharding)
- Apply ML to systems optimization (learned indexes)
- Build production-ready observability

### Timeline: 20 weeks (flexible based on chosen path)

---

## 📚 Phase 1: Foundation (Weeks 1-3)

### Objective
Build core LSM mechanics with proper durability and crash recovery.

### 1.1 MemTable Implementation
**Week 1**

#### Technical Specifications
```go
type MemTable struct {
    skipList    *SkipList
    size        int64
    memTableID  uint64
    readOnly    bool
    mu          sync.RWMutex
}

type SkipList struct {
    head     *Node
    maxLevel int
    rand     *rand.Rand
}
```

#### Implementation Tasks
- [ ] Implement concurrent skip list from scratch
  - Skip list with configurable max height (default: 12)
  - Lock-free reads using atomic pointers
  - Fine-grained locking for writes
- [ ] Add memory usage tracking
- [ ] Implement iterator interface
- [ ] Add bloom filter per MemTable
- [ ] Write comprehensive unit tests

#### Key Learning Points
- Probabilistic data structures
- Lock-free programming patterns
- Memory ordering in Go

### 1.2 Write-Ahead Log (WAL)
**Week 1-2**

#### Technical Specifications
```go
type WALEntry struct {
    SequenceNumber uint64
    Type          byte    // Put/Delete
    Key           []byte
    Value         []byte
    CRC32         uint32
}

type WAL struct {
    file       *os.File
    bufWriter  *bufio.Writer
    sync       bool     // fsync after each write
    encoder    *Encoder
}
```

#### Implementation Tasks
- [ ] Design binary log format with checksums
- [ ] Implement log writer with buffering
- [ ] Add configurable fsync behavior
- [ ] Build log reader for recovery
- [ ] Implement log rotation (max size: 64MB)
- [ ] Add corruption detection and repair
- [ ] Test crash recovery scenarios

#### Key Learning Points
- Durability guarantees (fsync, fdatasync)
- Binary encoding/decoding
- Checksum algorithms (CRC32)

### 1.3 SSTable Format
**Week 2**

#### Technical Specifications
```
SSTable Structure:
+----------------+
| Data Block 1   | 4KB blocks, compressed
+----------------+
| Data Block 2   |
+----------------+
| ...            |
+----------------+
| Index Block    | Binary search index
+----------------+
| Filter Block   | Bloom filter
+----------------+
| Footer         | 48 bytes fixed
+----------------+

Footer Format:
- Magic Number (8 bytes)
- Index Block Handle (16 bytes)
- Filter Block Handle (16 bytes)
- Version (4 bytes)
- CRC32 (4 bytes)
```

#### Implementation Tasks
- [ ] Design block-based file format
- [ ] Implement SSTable writer
  - Block compression (Snappy)
  - Index block generation
  - Bloom filter integration
- [ ] Implement SSTable reader
  - Memory-mapped file support
  - Block cache integration
- [ ] Add file validation and checksums
- [ ] Build SSTable iterator

### 1.4 Basic Compaction
**Week 3**

#### Technical Specifications
```go
type CompactionPicker interface {
    PickCompaction(levels []*Level) *Compaction
}

type SizeTieredCompactionPicker struct {
    minMergeWidth int  // Min files to merge (4)
    maxMergeWidth int  // Max files to merge (32)
    minFileSize   int64
}
```

#### Implementation Tasks
- [ ] Implement size-tiered compaction strategy
- [ ] Build background compaction goroutine
- [ ] Add compaction throttling
- [ ] Implement file deletion after compaction
- [ ] Add compaction metrics
- [ ] Test concurrent reads during compaction

### Phase 1 Testing Strategy
- [ ] Unit tests for each component (90% coverage)
- [ ] Integration test: 1M writes followed by recovery
- [ ] Crash test: Kill process during operations
- [ ] Benchmark: Compare with BadgerDB baseline

### Phase 1 Deliverables
- Working single-threaded KV store
- Crash recovery capability
- Basic benchmarks showing 100K+ ops/sec

---

## 📚 Phase 2: Read Optimizations (Weeks 4-5)

### Objective
Implement advanced data structures to optimize read performance.

### 2.1 Bloom Filters
**Week 4**

#### Technical Specifications
```go
type BloomFilter struct {
    bits     []uint64
    m        uint32   // Number of bits
    k        uint32   // Number of hash functions
    hashFunc func([]byte) (uint64, uint64)
}

// Target: 1% false positive rate
// Formula: m = -n*ln(p) / (ln(2)^2)
// For 10K keys, 1% FPR: ~96K bits (12KB)
```

#### Implementation Tasks
- [ ] Implement standard bloom filter
- [ ] Add configurable false positive rate
- [ ] Integrate with SSTable writer/reader
- [ ] Implement Cuckoo filter (supports delete)
- [ ] Add bloom filter stats to metrics
- [ ] Benchmark false positive rates

### 2.2 Block Cache
**Week 4**

#### Technical Specifications
```go
type BlockCache struct {
    lru      *LRUCache
    capacity int64
    mu       sync.RWMutex
    stats    CacheStats
}

type ARCCache struct {
    t1   *LRUCache  // Recent cache
    t2   *LRUCache  // Frequent cache
    b1   *GhostList // Recent evictions
    b2   *GhostList // Frequent evictions
    p    int        // Target size for t1
}
```

#### Implementation Tasks
- [ ] Implement thread-safe LRU cache
- [ ] Add size-based eviction
- [ ] Implement ARC (Adaptive Replacement Cache)
  - Balances recency vs frequency
  - Self-tuning based on workload
- [ ] Add cache warming on startup
- [ ] Implement cache stats and hit rates
- [ ] Test cache effectiveness

### 2.3 Compression
**Week 5**

#### Technical Specifications
```go
type CompressionType byte

const (
    NoCompression CompressionType = 0
    SnappyCompression CompressionType = 1
    ZstdCompression CompressionType = 2
)

type BlockCompressor interface {
    Compress(src []byte) []byte
    Decompress(src []byte) ([]byte, error)
    Type() CompressionType
}
```

#### Implementation Tasks
- [ ] Integrate Snappy compression
- [ ] Add Zstandard support (better ratio)
- [ ] Implement per-level compression settings
- [ ] Add compression ratio metrics
- [ ] Benchmark CPU vs space tradeoffs
- [ ] Test with different data patterns

### Phase 2 Testing Strategy
- [ ] Bloom filter accuracy tests
- [ ] Cache hit rate under various workloads
- [ ] Compression ratio benchmarks
- [ ] End-to-end read latency improvements

### Phase 2 Deliverables
- 10x reduction in unnecessary disk reads
- Configurable memory/disk tradeoffs
- P99 read latency < 1ms for cached data

---

## 📚 Phase 3: Concurrency & MVCC (Weeks 6-7)

### Objective
Implement multi-version concurrency control and transaction support.

### 3.1 MVCC Implementation
**Week 6**

#### Technical Specifications
```go
type InternalKey struct {
    UserKey  []byte
    Sequence uint64
    Type     KeyType // Put, Delete, Merge
}

type Snapshot struct {
    sequence uint64
    refCount int32
}

type MVCCIterator struct {
    iter     Iterator
    snapshot *Snapshot
    key      InternalKey
    value    []byte
}
```

#### Implementation Tasks
- [ ] Implement sequence number generation
- [ ] Modify MemTable to store InternalKey
- [ ] Update SSTable format for MVCC
- [ ] Implement snapshot mechanism
- [ ] Build MVCC-aware iterators
- [ ] Add garbage collection for old versions
- [ ] Test snapshot isolation

### 3.2 Transaction Support
**Week 6-7**

#### Technical Specifications
```go
type Transaction struct {
    db           *DB
    snapshot     *Snapshot
    writeBatch   *WriteBatch
    readSet      map[string]uint64  // Key -> Sequence
    writeSet     map[string][]byte
    state        TxnState
}

type TxnState int
const (
    TxnActive TxnState = iota
    TxnCommitted
    TxnAborted
)
```

#### Implementation Tasks
- [ ] Implement optimistic concurrency control
- [ ] Build write conflict detection
- [ ] Add rollback capability
- [ ] Implement WriteBatch atomicity
- [ ] Add deadlock detection
- [ ] Implement savepoints
- [ ] Test ACID properties

### 3.3 Serializable Snapshot Isolation (SSI)
**Week 7**

#### Implementation Tasks
- [ ] Track read/write dependencies
- [ ] Implement write-skew detection
- [ ] Build dependency graph
- [ ] Add transaction retry logic
- [ ] Test isolation anomalies
- [ ] Benchmark transaction throughput

### Phase 3 Testing Strategy
- [ ] Isolation level tests (dirty read, phantom read)
- [ ] Concurrent transaction stress tests
- [ ] Performance with high contention
- [ ] Verify ACID guarantees

### Phase 3 Deliverables
- Full ACID transaction support
- Snapshot isolation implementation
- No performance regression for non-transactional ops

---

## 📚 Phase 4: Advanced Compaction (Week 8)

### Objective
Implement sophisticated compaction strategies to minimize write amplification.

### 4.1 Leveled Compaction
**Week 8**

#### Technical Specifications
```go
type LeveledCompactionPicker struct {
    baseLevel           int
    levelMultiplier     int     // 10x per level
    maxBytesForLevel    []int64
    scoreForLevel       []float64
}

// Level structure:
// L0: 4 files (overlapping)
// L1: 10MB total (non-overlapping)
// L2: 100MB total
// L3: 1GB total
// ...
```

#### Implementation Tasks
- [ ] Implement level score calculation
- [ ] Build leveled compaction picker
- [ ] Add subcompactions for parallelism
- [ ] Implement level target size calculation
- [ ] Add dynamic level base selection
- [ ] Test write amplification reduction

### 4.2 Tiered + Leveled Hybrid
**Week 8**

#### Implementation Tasks
- [ ] Implement hybrid compaction strategy
- [ ] Add workload detection
- [ ] Build adaptive strategy switching
- [ ] Test under mixed workloads

### 4.3 Write Stall Prevention

#### Implementation Tasks
- [ ] Implement write throttling
- [ ] Add compaction debt tracking
- [ ] Build back-pressure mechanism
- [ ] Test stall prevention

### Phase 4 Deliverables
- Write amplification < 10x
- No write stalls under sustained load
- Compaction keeps up with writes

---

## 📚 Phase 5: Zero-Copy & Performance (Weeks 9-10)

### Objective
Implement OS-level optimizations for maximum performance.

### 5.1 Zero-Copy Reads
**Week 9**

#### Technical Specifications
```go
// Linux-specific optimizations
func (s *SSTable) SendFile(w io.Writer, offset, count int64) error {
    if tcp, ok := w.(*net.TCPConn); ok {
        // Use sendfile() syscall
        return syscall.Sendfile(tcp.Fd(), s.fd, &offset, int(count))
    }
    // Fallback to regular copy
}
```

#### Implementation Tasks
- [ ] Implement sendfile() for network sends
- [ ] Add splice() for pipe operations
- [ ] Use mmap for large value reads
- [ ] Implement scatter-gather I/O
- [ ] Add zero-copy metrics
- [ ] Benchmark latency improvements

### 5.2 Direct I/O
**Week 9**

#### Implementation Tasks
- [ ] Implement O_DIRECT for WAL writes
- [ ] Handle alignment requirements (4KB)
- [ ] Add direct I/O benchmarks
- [ ] Test with different storage media

### 5.3 Vectorized Operations
**Week 10**

#### Implementation Tasks
- [ ] Implement batch key comparison
- [ ] Add SIMD optimizations (if available)
- [ ] Build vectorized merge iterator
- [ ] Optimize hot paths with pprof

### 5.4 io_uring Integration
**Week 10**

#### Technical Specifications
```go
type IOUring struct {
    ring     *C.io_uring
    sqe      []*SubmissionEntry
    cqe      []*CompletionEntry
}
```

#### Implementation Tasks
- [ ] Integrate io_uring for async I/O
- [ ] Implement batched reads
- [ ] Add completion queue handling
- [ ] Test with high queue depth
- [ ] Benchmark vs traditional I/O

### Phase 5 Deliverables
- 50% reduction in P99 read latency
- Zero-copy for large values
- Saturate NVMe bandwidth

---

## 📚 Phase 6: Machine Learning Integration (Weeks 11-12)

### Objective
Apply ML techniques to optimize data structure performance.

### 6.1 Learned Index Structures
**Week 11**

#### Technical Specifications
```go
type LearnedIndex struct {
    model    LinearModel
    fallback *BTree
    error    float64
}

type LinearModel struct {
    slope     float64
    intercept float64
    trained   bool
}

type PiecewiseLinearModel struct {
    segments []LinearModel
    bounds   []float64
}
```

#### Implementation Tasks
- [ ] Implement linear regression for keys
- [ ] Build model training pipeline
- [ ] Add prediction with error bounds
- [ ] Implement fallback to binary search
- [ ] Build piecewise linear models
- [ ] Add model retraining on compaction
- [ ] Test with various key distributions
- [ ] Benchmark vs traditional indexes

### 6.2 Learned Bloom Filters
**Week 11-12**

#### Implementation Tasks
- [ ] Implement neural bloom filter
- [ ] Add online learning capability
- [ ] Compare space vs traditional bloom
- [ ] Test false positive rates

### 6.3 Adaptive Compaction with RL
**Week 12**

#### Technical Specifications
```go
type CompactionAgent struct {
    qTable    map[State]map[Action]float64
    epsilon   float64  // Exploration rate
    alpha     float64  // Learning rate
    gamma     float64  // Discount factor
}

type State struct {
    L0Size      int
    WriteRate   float64
    ReadRate    float64
    CompDebt    float64
}
```

#### Implementation Tasks
- [ ] Implement Q-learning agent
- [ ] Define state representation
- [ ] Build reward function
- [ ] Add exploration strategy
- [ ] Test learning convergence
- [ ] Compare with static strategies

### Phase 6 Deliverables
- 2x improvement in index lookup speed
- Research-quality learned index implementation
- Adaptive compaction based on workload

---

## 📚 Phase 7: Distributed System (Weeks 13-16)

### Objective
Transform single-node store into distributed database.

### 7.1 Consistent Hashing & Sharding
**Week 13**

#### Technical Specifications
```go
type ConsistentHash struct {
    hashFunc    func([]byte) uint32
    replicas    int
    ring        map[uint32]string  // hash -> node
    nodes       []string
    mu          sync.RWMutex
}

type ShardInfo struct {
    ShardID     uint32
    StartKey    []byte
    EndKey      []byte
    Replicas    []string
    Leader      string
}
```

#### Implementation Tasks
- [ ] Implement consistent hashing
- [ ] Add virtual nodes (replicas)
- [ ] Build shard assignment logic
- [ ] Implement key routing
- [ ] Add shard discovery service
- [ ] Test load distribution

### 7.2 Raft Consensus
**Week 13-14**

#### Technical Specifications
```go
type RaftNode struct {
    id          string
    peers       []string
    state       RaftState
    currentTerm uint64
    votedFor    string
    log         []LogEntry
    commitIndex uint64
    lastApplied uint64
}

type RaftState int
const (
    Follower RaftState = iota
    Candidate
    Leader
)
```

#### Implementation Tasks
- [ ] Integrate etcd/raft library
- [ ] Implement leader election
- [ ] Build log replication
- [ ] Add snapshot support
- [ ] Implement membership changes
- [ ] Test network partitions
- [ ] Verify safety properties

### 7.3 Multi-Raft Architecture
**Week 14-15**

#### Implementation Tasks
- [ ] Implement per-shard Raft groups
- [ ] Build shard coordinator
- [ ] Add cross-shard operations
- [ ] Implement shard splitting
- [ ] Add shard merging
- [ ] Test dynamic resharding

### 7.4 Distributed Transactions
**Week 15-16**

#### Technical Specifications
```go
type TwoPhaseCommit struct {
    txnID       string
    coordinator string
    participants map[string]*Participant
    state       TPCState
    timeout     time.Duration
}

type Percolator struct {
    startTS     uint64
    commitTS    uint64
    primary     []byte
    secondaries [][]byte
    writes      []*Write
}
```

#### Implementation Tasks
- [ ] Implement 2PC coordinator
- [ ] Build participant protocol
- [ ] Add timeout handling
- [ ] Implement Percolator model
- [ ] Add conflict resolution
- [ ] Build distributed deadlock detection
- [ ] Test transaction atomicity
- [ ] Benchmark cross-shard transactions

### Phase 7 Testing Strategy
- [ ] Jepsen-style tests
- [ ] Network partition simulation
- [ ] Leader failover testing
- [ ] Linearizability verification

### Phase 7 Deliverables
- Fully distributed KV store
- Raft-based replication
- Cross-shard ACID transactions
- 99.99% availability

---

## 📚 Phase 8: Tiered Storage (Weeks 17-18)

### Objective
Implement cloud-native storage tiering for cost optimization.

### 8.1 Storage Tier Management
**Week 17**

#### Technical Specifications
```go
type StorageTier int
const (
    HotTier  StorageTier = iota  // Local NVMe
    WarmTier                      // EBS/SSD
    ColdTier                      // S3
)

type TierManager struct {
    hot      StorageBackend
    warm     StorageBackend
    cold     StorageBackend
    policy   TieringPolicy
    tracker  AccessTracker
}
```

#### Implementation Tasks
- [ ] Define storage tier interfaces
- [ ] Implement S3 backend
- [ ] Add tier migration logic
- [ ] Build access tracking
- [ ] Implement tier policies
- [ ] Add cost calculation

### 8.2 Access Pattern Tracking
**Week 17-18**

#### Implementation Tasks
- [ ] Implement Count-Min Sketch
- [ ] Add per-key access counting
- [ ] Build heat map generation
- [ ] Add predictive prefetching
- [ ] Test tier migrations

### 8.3 Transparent Tier Access
**Week 18**

#### Implementation Tasks
- [ ] Implement lazy loading from S3
- [ ] Add tier-aware compaction
- [ ] Build tier caching layer
- [ ] Test cold tier performance

### Phase 8 Deliverables
- 90% cost reduction for cold data
- Transparent tier access
- < 100ms cold tier latency

---

## 📚 Phase 9: Observability (Weeks 19-20)

### Objective
Build production-grade monitoring and debugging capabilities.

### 9.1 Metrics & Monitoring
**Week 19**

#### Technical Specifications
```go
type Metrics struct {
    WriteOps      prometheus.Counter
    ReadOps       prometheus.Counter
    WriteLatency  prometheus.Histogram
    ReadLatency   prometheus.Histogram
    CompactionTime prometheus.Histogram
    WriteAmp      prometheus.Gauge
    SpaceAmp      prometheus.Gauge
}
```

#### Implementation Tasks
- [ ] Integrate Prometheus client
- [ ] Export key metrics
- [ ] Add custom metrics
- [ ] Build Grafana dashboards
- [ ] Add alerting rules
- [ ] Test metric accuracy

### 9.2 Distributed Tracing
**Week 19**

#### Implementation Tasks
- [ ] Integrate OpenTelemetry
- [ ] Add trace propagation
- [ ] Implement span creation
- [ ] Build trace visualization
- [ ] Test distributed traces

### 9.3 Debug UI
**Week 20**

#### Implementation Tasks
- [ ] Build web-based admin UI
- [ ] Add LSM tree visualization
- [ ] Show compaction progress
- [ ] Display key distribution
- [ ] Add performance profiler
- [ ] Build query interface

### Phase 9 Deliverables
- Complete observability stack
- Real-time performance monitoring
- Debugging tools for production

---

## 🧪 Testing Strategy

### Unit Testing
- Minimum 90% code coverage
- Property-based testing for data structures
- Concurrent operation testing

### Integration Testing
- End-to-end scenarios
- Multi-node cluster tests
- Failure injection

### Performance Testing
- YCSB benchmarks
- Stress testing under load
- Memory leak detection

### Chaos Testing
- Random node failures
- Network partitions
- Disk corruption
- Clock skew

---

## 📊 Benchmarking Plan

### Workloads
1. **YCSB-A**: 50% reads, 50% writes
2. **YCSB-B**: 95% reads, 5% writes
3. **YCSB-C**: 100% reads
4. **YCSB-D**: 95% reads (latest)
5. **YCSB-E**: 95% scans, 5% writes
6. **YCSB-F**: 50% reads, 50% read-modify-write

### Metrics
- Throughput (ops/sec)
- Latency (P50, P95, P99, P999)
- Write amplification factor
- Space amplification factor
- CPU and memory usage

### Comparison Targets
- BadgerDB (Go baseline)
- RocksDB (Industry standard)
- Pebble (CockroachDB's fork)

---

## 🎯 Success Criteria

### Phase-wise Goals
1. **Foundation**: 100K+ ops/sec single-threaded
2. **Read Opts**: P99 < 1ms for cached reads
3. **MVCC**: No regression, full ACID
4. **Compaction**: Write amp < 10x
5. **Zero-Copy**: 50% latency reduction
6. **ML**: 2x index performance
7. **Distributed**: 99.99% availability
8. **Tiered**: 90% cost reduction
9. **Observability**: Production-ready

### Overall Project Goals
- Production-grade distributed KV store
- Performance matching RocksDB
- Novel research contribution (learned indexes)
- Comprehensive test coverage
- Clear documentation

---

## 📚 Resources

### Essential Reading
1. **Books**
   - "Database Internals" by Alex Petrov
   - "Designing Data-Intensive Applications" by Martin Kleppmann
   - "Distributed Systems" by Maarten van Steen

2. **Papers**
   - "The Log-Structured Merge-Tree" (O'Neil et al., 1996)
   - "Bigtable: A Distributed Storage System" (Google, 2006)
   - "In Search of an Understandable Consensus Algorithm" (Raft, 2014)
   - "The Case for Learned Index Structures" (Kraska et al., 2018)

3. **Code to Study**
   - BadgerDB (simple LSM in Go)
   - Pebble (production LSM in Go)
   - etcd (Raft implementation)
   - RocksDB (C++ reference)

### Development Tools
- Go 1.21+
- Linux (for io_uring, O_DIRECT)
- Docker for distributed testing
- Prometheus + Grafana
- pprof for profiling

---

## 🚀 Getting Started

### Week 1 Checklist
1. [ ] Set up Go development environment
2. [ ] Create project structure
3. [ ] Implement basic skip list
4. [ ] Write first unit tests
5. [ ] Set up CI/CD pipeline
6. [ ] Begin WAL implementation

### Project Structure
```
lsm-kv/
├── cmd/
│   ├── server/
│   └── cli/
├── internal/
│   ├── memtable/
│   ├── wal/
│   ├── sstable/
│   ├── compaction/
│   ├── cache/
│   ├── mvcc/
│   ├── raft/
│   └── storage/
├── pkg/
│   ├── client/
│   └── proto/
├── test/
│   ├── unit/
│   ├── integration/
│   └── chaos/
└── docs/
    ├── design/
    └── api/
```

---

## 🎓 Alternative Paths

### Path A: Single-Node Focus (12 weeks)
Skip phases 7-8, deep dive into ML optimizations

### Path B: Distributed Focus (16 weeks)
Skip phase 6, extend distributed features

### Path C: Full Implementation (20 weeks)
Complete all phases for maximum learning

Choose based on your goals and available time!
