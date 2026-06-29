// Types mirror the Go model in internal/model/model.go.

export interface Resource {
  cpuCores: number;
  memoryBytes: number;
}

export interface UsageStats {
  p50: Resource;
  p95: Resource;
  p99: Resource;
  max: Resource;
  current: Resource;
}

export interface Container {
  name: string;
  requests: Resource;
  limits: Resource;
  usage: UsageStats;
}

export interface Pod {
  name: string;
  namespace: string;
  nodeName: string;
  phase: string;
  containers: Container[];
  requests: Resource;
  usage: Resource;
  costPerHour: number;
  costPerMonth: number;
}

export interface Node {
  name: string;
  instanceType: string;
  region: string;
  provider: string;
  capacity: Resource;
  allocatable: Resource;
  hourlyCost: number;
  priceSource: string;
}

export interface NamespaceCost {
  name: string;
  podCount: number;
  requests: Resource;
  usage: Resource;
  costPerHour: number;
  costPerMonth: number;
}

export interface CloudCost {
  provider: string;
  status: string;
  currency: string;
  monthToDate: number;
  forecast: number;
  byService?: Record<string, number>;
  message?: string;
  lastUpdated: string;
}

export type RecommendationType =
  | "over_provisioned"
  | "under_provisioned"
  | "optimal"
  | "missing_requests";

export interface Recommendation {
  namespace: string;
  pod: string;
  container: string;
  type: RecommendationType;
  currentRequests: Resource;
  currentLimits: Resource;
  suggestedMin: Resource;
  suggestedMax: Resource;
  monthlySavings: number;
  rationale: string;
}

export interface ClusterSummary {
  nodeCount: number;
  podCount: number;
  namespaceCount: number;
  totalCostPerHour: number;
  totalCostPerMonth: number;
  allocatedCostPerMonth: number;
  idleCostPerMonth: number;
  potentialSavings: number;
  capacity: Resource;
  usage: Resource;
}

export interface ClusterInfo {
  cluster: string;
  generatedAt: string;
  dataSource: string;
  nodeCount: number;
  podCount: number;
  namespaceCount: number;
  totalCostPerMonth: number;
  potentialSavings: number;
  local: boolean;
}

export interface Snapshot {
  cluster: string;
  generatedAt: string;
  summary: ClusterSummary;
  nodes: Node[];
  pods: Pod[];
  namespaces: NamespaceCost[];
  clouds: CloudCost[];
  recommendations: Recommendation[];
  dataSource: string;
}
