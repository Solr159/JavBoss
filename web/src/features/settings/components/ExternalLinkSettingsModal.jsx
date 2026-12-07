import AppModal from '@/shared/ui/AppModal'
import ExternalLinkSettings from '@/features/settings/components/ExternalLinkSettings'
import { zh } from '@/utils/i18n'

export default function ExternalLinkSettingsModal({ open, onClose }) {
  return (
    <AppModal
      open={open}
      ariaLabel={zh('外链跳转', 'External links')}
      className="p-4"
      contentClassName="flex max-h-[90dvh] w-full max-w-3xl flex-col overflow-hidden rounded-2xl bg-slate-50 shadow-2xl dark:bg-ui-canvas"
      onClose={onClose}
    >
      <ExternalLinkSettings onClose={onClose} />
    </AppModal>
  )
}
