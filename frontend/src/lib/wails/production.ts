import {EventsOn} from '../../../wailsjs/runtime/runtime'
import {CheckDevice, CheckIntegrity, ListRepository, PreviewRelease, DiscardPackage, GetConfig, UpdateConfig, List, SetEnabled, SetNativeAccess, SetRestrictedAccess, PreviewPackage, InstallPackage, UpdatePackage, UninstallPackage} from '../../../wailsjs/go/main/PluginsAPI'
import {GetStatus, GetDiagnostics, ReportFrontendError} from '../../../wailsjs/go/main/RuntimeAPI'
import {Get, Save, Validate, GetProcessing, ValidateProcessing, SaveProcessing, StartProcessingPreview, UpdateProcessingPreview, StopProcessingPreview} from '../../../wailsjs/go/main/SettingsAPI'

import {createListenerPort, type WailsPorts} from './ports'
import type {DiagnosticsWire, PluginListWire, PluginMutationWire, ProcessingPreviewWire, ProcessingSampleWire, ProcessingSaveWire, ProcessingSettingsWire, ProcessingValidationWire, ProcessingWire, RuntimeWire, SettingsCandidate, SettingsSaveWire, SettingsValidationWire, SettingsWire} from './types'

const runtimeChanged = createListenerPort<unknown>((emit) => subscribe('vrcft:v1:runtime-status', emit))
const pluginsChanged = createListenerPort<unknown>((emit) => subscribe('vrcft:v1:plugins-changed', emit))
const settingsChanged = createListenerPort<unknown>((emit) => subscribe('vrcft:v1:settings-changed', emit))
const processingSamples = createListenerPort<ProcessingSampleWire>((emit) => subscribe('vrcft:v1:processing-sample', emit))

export function productionPorts(): WailsPorts {
  return {
    runtime: {
      getDiagnostics() { return GetDiagnostics() as Promise<DiagnosticsWire> },
      reportFrontendError(stage, message) { return ReportFrontendError(stage, message) },
      getStatus() {
        return GetStatus() as Promise<RuntimeWire>
      },
      onChanged(listener) {
        return runtimeChanged.onChanged(listener)
      },
    },
    plugins: {
      listRepository: index => ListRepository(index),
      previewRelease: token => PreviewRelease(token),
      discardPackage: token => DiscardPackage(token),
      checkDevice: id => CheckDevice(id),
      checkIntegrity: (id, token) => CheckIntegrity(id, token),
      getConfig: id => GetConfig(id),
      updateConfig: (id, revision, data) => UpdateConfig(id, revision, data),
      previewPackage: () => PreviewPackage(),
      updatePackage: (token, mode) => UpdatePackage(token, mode),
      installPackage: (token, reuse) => InstallPackage(token, reuse),
      uninstallPackage: (id, token) => UninstallPackage(id, token),
      list() {
        return List() as Promise<PluginListWire>
      },
      setRestrictedAccess(pluginId, token) {
        return SetRestrictedAccess(pluginId, token) as Promise<PluginMutationWire>
      },
      setNativeAccess(pluginId, token, allow) {
        return SetNativeAccess(pluginId, token, allow) as Promise<PluginMutationWire>
      },
      setEnabled(pluginId, enabled) {
        return SetEnabled(pluginId, enabled) as Promise<PluginMutationWire>
      },
      onChanged(listener) {
        return pluginsChanged.onChanged(listener)
      },
    },
    settings: {
      get() {
        return Get() as Promise<SettingsWire>
      },
      validate(candidate: SettingsCandidate) {
        return Validate(candidate as Parameters<typeof Validate>[0]) as Promise<SettingsValidationWire>
      },
      save(expectedRevision, candidate) {
        return Save(expectedRevision, candidate as Parameters<typeof Save>[1]) as Promise<SettingsSaveWire>
      },
      onChanged(listener) {
        return settingsChanged.onChanged(listener)
      },
    },
    processing: {
      get() { return GetProcessing() as Promise<ProcessingWire> },
      validate(value) { return ValidateProcessing(value as Parameters<typeof ValidateProcessing>[0]) as Promise<ProcessingValidationWire> },
      save(expected, proposed) { return SaveProcessing(expected as Parameters<typeof SaveProcessing>[0], proposed as Parameters<typeof SaveProcessing>[1]) as Promise<ProcessingSaveWire> },
      startPreview(channels, draft) { return StartProcessingPreview(channels, draft as Parameters<typeof StartProcessingPreview>[1]) as Promise<ProcessingPreviewWire> },
      updatePreview(token, draft) { return UpdateProcessingPreview(token, draft as Parameters<typeof UpdateProcessingPreview>[1]) as Promise<ProcessingPreviewWire> },
      stopPreview(token) { return StopProcessingPreview(token) as Promise<ProcessingPreviewWire> },
      onSample(listener) { return processingSamples.onChanged(listener) },
    },
  }
}

function subscribe<T>(eventName: string, emit: (value: T) => void) {
  return EventsOn(eventName, (...values: unknown[]) => {
    emit(values[0] as T)
  })
}
