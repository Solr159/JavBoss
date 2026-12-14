import { Tab, Tabs } from '@mui/material'

export default function SettingsTabs({ label, tabs, value, onChange }) {
  return (
    <Tabs
      aria-label={label}
      value={value}
      onChange={(_, next) => onChange(next)}
      variant="scrollable"
      allowScrollButtonsMobile
      selectionFollowsFocus
      sx={{
        minHeight: 40,
        borderBottom: '1px solid var(--theme-border, #e2e8f0)',
        '& .MuiTabs-list': { gap: { xs: 2, sm: 3 } },
        '& .MuiTabs-indicator': {
          backgroundColor: 'var(--theme-blue-text, #2563eb)',
          borderRadius: '2px 2px 0 0',
        },
        '& .MuiTab-root': {
          minWidth: 0,
          minHeight: 40,
          px: 0.5,
          py: 1,
          fontFamily: 'inherit',
          fontSize: '0.875rem',
          letterSpacing: 'normal',
          textTransform: 'none',
          whiteSpace: 'nowrap',
          color: 'var(--theme-secondary, #475569)',
          '&:hover': { color: 'var(--theme-text, #0f172a)' },
          '&.Mui-selected': { color: 'var(--theme-blue-text, #2563eb)', fontWeight: 600 },
          '&.Mui-focusVisible': { outline: '2px solid currentColor', outlineOffset: -2 },
        },
      }}
    >
      {tabs.map(({ key, label }) => (
        <Tab key={key} value={key} label={label} disableRipple />
      ))}
    </Tabs>
  )
}
