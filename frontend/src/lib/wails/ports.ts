import type {
  DiagnosticsWire,
  PluginListWire,
  PluginConfigWire,
  PackagePreviewWire,
  RepositoryListing,
  PluginMutationWire,
  ProcessingSaveWire,
  ProcessingPreviewWire,
  ProcessingSampleWire,
  ProcessingSettingsWire,
  ProcessingValidationWire,
  ProcessingWire,
  RuntimeWire,
  SettingsCandidate,
  SettingsSaveWire,
  SettingsValidationWire,
  SettingsWire,
} from './types'

export type Stop = () => void

export interface RuntimePort {
  getStatus(): Promise<RuntimeWire>
  getDiagnostics?(): Promise<DiagnosticsWire>
  reportFrontendError?(stage: string, message: string): Promise<void>
  onChanged(listener: (value: unknown) => void): Stop
}

export interface PluginsPort {
  setRestrictedAccess?(pluginId: string, token: string): Promise<PluginMutationWire>
  checkIntegrity?(id: string, token: string): Promise<string>
  checkDevice?(id: string): Promise<{port: number; process: string; protocol: string}>
  getConfig?(id: string): Promise<PluginConfigWire>
  updateConfig?(id: string, revision: number, data: string): Promise<PluginMutationWire>
  listRepository?(index: string): Promise<RepositoryListing>
  previewRelease?(token: string): Promise<PackagePreviewWire>
  discardPackage?(token: string): Promise<void>
  previewPackage?(): Promise<PackagePreviewWire>
  updatePackage?(token: string, mode: 'restricted' | 'native'): Promise<string>
  installPackage?(token: string, reuse: boolean): Promise<boolean>
  uninstallPackage?(id: string, token: string): Promise<boolean>
  list(): Promise<PluginListWire>
  setEnabled(pluginId: string, enabled: boolean): Promise<PluginMutationWire>
  setNativeAccess?(pluginId: string, token: string, allow: boolean): Promise<PluginMutationWire>
  onChanged(listener: (value: unknown) => void): Stop
}

export interface SettingsPort {
  get(): Promise<SettingsWire>
  validate(candidate: SettingsCandidate): Promise<SettingsValidationWire>
  save(expectedRevision: number, candidate: SettingsCandidate): Promise<SettingsSaveWire>
  onChanged(listener: (value: unknown) => void): Stop
}

export interface ProcessingPort {
  get(): Promise<ProcessingWire>
  validate(candidate: ProcessingSettingsWire): Promise<ProcessingValidationWire>
  save(expected: ProcessingSettingsWire, proposed: ProcessingSettingsWire): Promise<ProcessingSaveWire>
  startPreview?(channels: string[], draft: ProcessingSettingsWire | null): Promise<ProcessingPreviewWire>
  updatePreview?(token: number, draft: ProcessingSettingsWire): Promise<ProcessingPreviewWire>
  stopPreview?(token: number): Promise<ProcessingPreviewWire>
  onSample?(listener: (value: ProcessingSampleWire) => void): Stop
}

export interface WailsPorts {
  runtime: RuntimePort
  plugins: PluginsPort
  settings: SettingsPort
  processing?: ProcessingPort
}

export interface MockPortEvents {
  runtime(value: unknown): void
  plugins(value: unknown): void
  settings(value: unknown): void
}

export interface ListenerPort<T> {
  emit(value: T): void
  onChanged(listener: (value: T) => void): Stop
}

export function createListenerPort<T>(connect?: (emit: (value: T) => void) => Stop): ListenerPort<T> {
  const listeners = new Map<number, (value: T) => void>()
  let nextID = 0
  let disconnect: Stop | null = null

  const emit = (value: T) => {
    for (const listener of [...listeners.values()]) {
      listener(value)
    }
  }

  return {
    emit,
    onChanged(listener) {
      if (listeners.size === 0 && connect !== undefined) {
        disconnect = connect(emit)
      }

      const id = nextID
      nextID += 1
      listeners.set(id, listener)

      let stopped = false

      return () => {
        if (stopped) {
          return
        }

        stopped = true
        listeners.delete(id)

        if (listeners.size === 0 && disconnect !== null) {
          const stop = disconnect
          disconnect = null
          stop()
        }
      }
    },
  }
}
