import { SettingsView } from "@/features/auth/components/settings-view"
import { RegistriesSection } from "@/features/registry/components/registries-section"

export function SettingsRoute() {
  return <SettingsView registriesSlot={<RegistriesSection />} />
}
