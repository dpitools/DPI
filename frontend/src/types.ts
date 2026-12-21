export interface Field {
  Name: string;
  Value: string;
  Offset: number;
  Length: number;
  Children?: Field[];
}
export interface Packet {
  Number: number;
  Timestamp: string;
  Source: string;
  Destination: string;
  SrcPort: number;
  DstPort: number;
  Protocol: string;
  Info: string;
  FlowID: string;
  Length: number;
  CaptureLength: number;
  LinkType: number;
  Interface: number;
  Seq: number;
  Ack: number;
  Flags: string;
  Window: number;
  Scale: number | null;
  TSval: number | null;
  TSecr: number | null;
  PayloadLength: number;
  HeaderLength: number;
  TTL: number;
  Checksum: string;
  Warnings: string[];
  Analysis: string[];
}
export interface Stats {
  State: string;
  Error: string;
  FileID: string;
  Interface: string;
  Packets: number;
  Bytes: number;
  DecodeErrors: number;
  DisplayEvicted: number;
  PipelineDrops: number;
  StorageFailures: number;
  FlowEvictions: number;
  BackendDrops: number | null;
  Started: string;
  Protocols: Record<string, number>;
  Retained: number;
  Paused: boolean;
}
export interface Direction {
  Endpoint: string;
  Initial: number | null;
  Next: number | null;
  Ack: number;
  Window: number;
  Scale: number | null;
  EffectiveWindow: number | null;
  TSRecent: number | null;
  TimestampOffered: boolean;
  Packets: number;
  Bytes: number;
  Retransmissions: number;
  OutOfOrder: number;
  Overlaps: number;
  DuplicateACKs: number;
  Truncated: boolean;
}
export interface Flow {
  ID: string;
  Client: string;
  Server: string;
  Transport: string;
  State: string;
  StateEvidence: string;
  Start: string;
  End: string;
  Directions: [Direction, Direction];
  Packets: number;
  Bytes: number;
  Resets: number;
  Handshake: boolean;
  HandshakeMissing: boolean;
  WindowNegotiated: boolean;
  Protocols: string[];
}
export interface Stream {
  Direction: number;
  Endpoint: string;
  Text: string;
  Hex: string;
  Confidence: string;
  Bytes: number;
  Gaps: number;
  Overlaps: number;
  Truncated: boolean;
  SequenceBase: number;
}
export interface CaptureInterface {
  ID: string;
  Name: string;
  Description: string;
  MAC: string;
  Backend: string;
  Status: string;
  Permission: string;
  Index: number;
  MTU: number;
  Addresses: string[];
  CaptureSupported: boolean;
}
export interface Method {
  StableID?: string;
  ImplementationStatus?: string;
  ValidationStatus?: string;
  ExecutionHandler?: string;
  Variants?: string[];
  ResearchVariantResults?: {
    Name: string;
    SourceID: string;
    CountryResults: Record<string, string>;
    Limitations: string;
  }[];
  ID: number;
  Name: string;
  Description: string;
  Prerequisites: string;
  Role: string;
  Status: string;
  Evidence: string;
  Source: string[];
  Type: string;
  Category: string;
  Protocol: string;
  Dependencies: string[];
  Ownership: string[];
  Platforms: string[];
  TestModes: string[];
  Privileges: string;
  Environment: string;
  EndpointRequirements: string;
  Limitations: string[];
  EvidenceLevel: string;
  EvidenceIDs: string[];
  References: ResearchReference[];
  LiveStatus: string;
  Implementation: string;
}
export interface VariantCapability {
  Variant: number;
  Name: string;
  Available: boolean;
  Missing: string[];
}
export interface MethodModeCapability {
  Mode: string;
  Available: boolean;
  SupportedVariants: number[];
  VariantRequirements: VariantCapability[];
  Requirements: string[];
  EvidenceBoundary: string;
}
export interface MethodCapability {
  ID: number;
  Name: string;
  Role: string;
  Protocol: string;
  Variants: string[];
  Modes: MethodModeCapability[];
  EvidenceBoundary: string;
}
export interface CaptureFile {
  ID: string;
  Name: string;
  Kind: string;
  Created: string;
  Size: number;
}
export interface Detail {
  Packet: Packet;
  Fields: Field[];
  Hex: string;
  CaptureLength: number;
}
export interface Trial {
  Number: number;
  Outcome: string;
  Diverged: boolean;
  DurationMS: number;
}
export interface LiveExecution {
  Pipeline?: {Name: string; State: string; Detail: string; Started: string; Ended: string}[];
  Browser?: unknown;
  NetworkPath?: unknown;
  Status: string;
  Interface: string;
  Target: string;
  Started: string;
  Ended: string;
  CaptureCoverage: string;
  Outcome: Record<string, string>;
  MissingRequirements?: string[];
  Errors?: string[];
  Plans?: unknown[];
  Stages?: unknown[];
  Captures?: {
    Phase: string; FileID: string; FileName: string; Filter: string;
    Packets: number; Bytes: number; Flows: unknown; ProtocolAnalysis: unknown;
    PacketDetails: unknown; PacketDetailsTruncated: boolean;
  }[];
}
export interface Experiment {
  Config?: {
    Method: number;
    Variant: number;
    Chain?: { Method: number; Variant: number }[];
    Browser?: { Browser: string; URL: string; Mode: string; Interface?: string; Baseline?: boolean; ObservationOnly?: boolean };
  };
  Live?: LiveExecution;
  Error?: string;
  Assessment?: {
    Outcome: string;
    Level: string;
    Detail: string;
    EndpointMeasured: boolean;
    ApplicationSucceeded: boolean;
  };
  Scenario?: unknown;
  Migration?: {
    EndpointHandshakeCompleted: boolean;
    PathValidated: boolean;
    ConnectionContinuous: boolean;
    ApplicationContinuous: boolean;
    Events: unknown[];
    Evidence: string;
  };
  MethodObservations?: unknown;
  ID: string;
  Method: number;
  Name: string;
  Execution: string;
  Outcome: string;
  Evidence: string;
  Profile: string;
  Started: string;
  Ended: string;
  Trials: Trial[];
  Files: string[];
  Inspector: any;
  EndpointModel: any;
  Baseline: any;
  SelectedStrategy: number;
  PathContext: unknown;
  Type?: string;
  Classification?: string;
  Environment?: string;
  ObservationMode?: string;
  Platform?: string;
  Analysis?: unknown;
  BaselineAnalysis?: unknown;
  Comparison?: ParserReport;
  Compatibility?: Compatibility;
  Artifacts?: ResearchArtifact[];
  Endpoint?: EndpointObservation;
  BaselineEndpoint?: EndpointObservation;
  Stages?: { Name: string; State: string; Detail: string; At: string }[];
}

export interface ResearchReference {
  ID: string;
  Title: string;
  URL?: string;
  Kind?: string;
  Environment?: string;
  Country?: string;
  Date?: string;
  PublicationDate?: string;
  MeasurementDate?: string;
  ExperimentDate?: string;
  Limitations?: string;
  Authors?: string[];
  EvidenceLevel?: string;
  FieldValidatedByMedoDPI?: boolean;
  MethodIDs?: number[];
}
export interface Dependency {
  ID: string;
  Description: string;
  Available: boolean;
  Modes: string[];
  Reason: string;
}
export interface Compatibility {
  Method: number;
  Mode: string;
  Available: boolean;
  Dependencies: Dependency[];
  Missing: string[];
  Evidence: string;
}
export interface ResearchArtifact {
  ID: string;
  Name: string;
  SHA256: string;
  MediaType: string;
  Coverage: string;
  Bytes: number;
}
export interface EndpointObservation {
  Implementation: string;
  Version: string;
  Address: string;
  Outcome: string;
  Error: string;
  RequestSHA256: string;
  ResponseSHA256: string;
  ExpectedResponseSHA256: string;
  ProtocolAccepted: boolean;
  ApplicationSucceeded: boolean;
  HandshakeComplete: boolean;
  DurationMS: number;
  InputBytes: number;
  WireBytes: number;
  WriteChunks: number;
  TLS?: unknown;
  Method?: string;
  RequestTarget?: string;
  Host?: string;
  MethodEvidence?: unknown;
}
export interface ParserProfile {
  ID: string;
  Name: string;
  Implementation: string;
  Version: string;
  Standards: string;
  Framing: string;
  HostRule: string;
  Limitations: string;
  Protocols: string[];
  Experimental: boolean;
}
export interface ParserResult {
  Protocol: string;
  Profile: string;
  Implementation: string;
  Version: string;
  Complete: boolean;
  Boundaries: { Kind: string; Start: number; End: number }[];
  Fields: Record<string, unknown>;
  Normalized: unknown;
  Unconsumed: number;
  Errors: { Offset: number; Message: string }[];
  Warnings: string[];
  Evidence: string;
}
export interface ParserReport {
  ID?: string;
  Created?: string;
  ArtifactSHA256: string;
  InputBytes: number;
  Results: ParserResult[];
  Differences: {
    LeftProfile: string;
    RightProfile: string;
    Path: string;
    Left: unknown;
    Right: unknown;
  }[];
  Truncated: boolean;
  Evidence: string;
}
