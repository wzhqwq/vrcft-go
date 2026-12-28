export interface ProblemWire {
  code: string
  message: string
  field?: string
  currentRevision?: number
}

export interface RuntimeWire {
  revision: number
  updatedAt: string
  phase: string
  platformSupported: boolean
  application?: RuntimeApplicationWire | null
  problem?: ProblemWire | null
}

export interface DiagnosticEntryWire {
  id: string
  time: string
  level: string
  component: string
  stage: string
  message: string
}

export interface DiagnosticsWire {
  entries: DiagnosticEntryWire[]
  failure?: DiagnosticEntryWire | null
  logPath: string
  diskError: string
}

export interface RuntimeApplicationWire {
  lifecycle: string
  avatarId: string
  avatarName: string
  planGeneration: number
  planStatus: string
  planSource: string
  configPath: string
  configId: string
  generationExhausted: boolean
  planParameters: ParameterDriveWire[]
  osc: RuntimeOscWire
  pluginFailures: PluginControlFailureWire[] | null
  planError?: string
  runtimeError?: string
}

export interface ParameterDriveWire { name: string; driven: boolean }

export interface RuntimeOscWire {
  running: boolean
  connected: boolean
  hasTarget: boolean
  targetMode: string
  target: OscTargetWire
  lastError?: string
}

export interface OscTargetWire {
  host: string
  port: number
}

export interface PluginControlFailureWire {
  pluginId: string
  operation: string
  message: string
}

export interface PluginListWire {
  safeMode?: boolean
  revision: number
  updatedAt: string
  plugins: PluginWire[]
  problem?: ProblemWire | null
}

export interface RepositoryListing {
  items: {id: string; name: string; version: string; token: string}[]
  issue?: string
}

export interface PackagePreviewWire {
  repository?: string
  current?: {
    repository?: string
    version: string
    publisher: string
    supportsRestricted: boolean
    loopbackUDP: number
    capabilities: string[]
    grant: string
    enabled: boolean
  }
  supportsRestricted?: boolean
  loopbackUDP?: number
  token?: string
  issue?: string
  id?: string
  name?: string
  version?: string
  publisher?: string
  digest?: string
  capabilities?: string[]
}

export interface PluginWire {
  crashPaused?: boolean
  pauseFailed?: boolean
  cleanupPending?: boolean
  repository?: string
  hasConfigForm?: boolean
  supportsRestricted?: boolean
  configurablePort?: boolean
  restrictedAuthorized?: boolean
  loopbackUDP?: number
  nativeToken?: string
  nativeAuthorized?: boolean
  nativeUnavailable?: boolean
  pluginSource?: string
  id: string
  name: string
  description: string
  version: string
  capabilities: string[]
  enabled: boolean
  active: boolean
  state: string
  configRevision: number
  frameRate: number
  consecutiveFailures: number
  restartCount: number
  installedAt: string
  lastEnabledAt?: string | null
  startedAt?: string | null
  lastHeartbeatAt?: string | null
  lastFrameAt?: string | null
  nextRestartAt?: string | null
  lastError?: string
	deviceStatus?: {state: string; message?: string}
	troubleshooting?: {'en-US': string[]; 'zh-CN': string[]}
}

export interface PluginField {
  key: string
  type: string
  'en-US': string
  'zh-CN': string
  default: string
  min?: number
  max?: number
  options?: string[]
}

export interface PluginConfigWire {
  form?: {fields: PluginField[]}
  revision: number
  updatedAt: string
  pluginId: string
  configRevision: number
  data: string
  problem?: ProblemWire | null
}

export interface PluginMutationWire {
  revision: number
  updatedAt: string
  pluginId: string
  problem?: ProblemWire | null
}

export interface SettingsWire {
  revision: number
  updatedAt: string
  fileRevision: number
  settings: SettingsCandidate
  problem?: ProblemWire | null
}

export interface SettingsValidationWire {
  revision: number
  updatedAt: string
  settings: SettingsCandidate
  problem?: ProblemWire | null
}

export interface SettingsSaveWire {
  revision: number
  updatedAt: string
  fileRevision: number
  settings: SettingsCandidate
  restartRequired: boolean
  problem?: ProblemWire | null
}

export interface SettingsCandidate {
  avatar: AvatarSettingsWire
  plugins: PluginsSettingsWire
  processing: ProcessingSettingsWire
  osc: OscSettingsWire
}

export interface AvatarSettingsWire {
  oscRoot: string
  fallbackPath: string
}

export interface PluginsSettingsWire {
  devRoots: string[] | null
}

export interface ProcessingSettingsWire {
  defaultChannel: ProcessingChannelWire
  overrides: ProcessingOverrideWire[] | null
  activeStaleAfterMs: number
  mutualExclusion: (string[] | null)[] | null
}

export interface ProcessingWire {
  revision: number
  updatedAt: string
  fileRevision: number
  processing: ProcessingSettingsWire
  problem?: ProblemWire | null
}

export interface ProcessingValidationWire {
  revision: number
  updatedAt: string
  processing: ProcessingSettingsWire
  problem?: ProblemWire | null
}

export interface ProcessingSaveWire extends ProcessingWire {
  persisted: boolean
  applied: boolean
}

export interface ProcessingSampleChannelWire {
  channel: string
  input: number
  inputValid: boolean
  applied: number
  appliedValid: boolean
  draft: number
  draftValid: boolean
}

export interface ProcessingSampleWire {
  token: number
  generation: number
  revision: number
  atNs: number
  warmup: boolean
  channels: ProcessingSampleChannelWire[]
}

export interface ProcessingPreviewWire {token: number; problem?: ProblemWire | null}

export interface ProcessingOverrideWire {
  name: string
  channel: ProcessingChannelWire
}

export interface ProcessingChannelWire {
  calibration: CalibrationWire
  tuning: TuningWire
  filter: FilterWire
  dropout: DropoutWire
}

export interface CalibrationWire {
  enabled: boolean
  neutral: number
  min: number
  max: number
  gain: number
  invert: boolean
}

export interface TuningWire {
  deadzone: number
  gain: number
  exponent: number
  clampEnabled: boolean
  clampMin: number
  clampMax: number
}

export interface FilterWire {
  mode: string
  emaAlpha: number
  minCutoff: number
  beta: number
  derivativeCutoff: number
}

export interface DropoutWire {
  holdDurationMs: number
  decayDurationMs: number
  staleAfterMs: number
}

export interface OscSettingsWire {
  targetMode: string
  preferredService: string
  manualHost: string
  manualPort: number
}
