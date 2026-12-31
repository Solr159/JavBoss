import { createContext, useContext, useEffect, useLayoutEffect, useMemo, useState } from 'react'
import { createTheme, ThemeProvider } from '@mui/material'
import {
  applyTheme,
  normalizeTheme,
  readTheme,
  resolveTheme,
  SYSTEM_THEME_QUERY,
  THEME_STORAGE_KEY,
} from '@/app/theme/preferences'

const ThemeContext = createContext({ preference: 'light', setPreference: null })

export function useAppTheme() {
  return useContext(ThemeContext)
}

export default function AppThemeProvider({ children }) {
  const [preference, updatePreference] = useState(readTheme)
  const [systemDark, setSystemDark] = useState(() => matchMedia(SYSTEM_THEME_QUERY).matches)
  const mode = resolveTheme(preference, systemDark)

  useLayoutEffect(() => applyTheme(mode), [mode])

  useEffect(() => {
    const media = matchMedia(SYSTEM_THEME_QUERY)
    const onSystemChange = () => setSystemDark(media.matches)
    const onStorage = (event) => {
      if (event.key === THEME_STORAGE_KEY || event.key === null) updatePreference(readTheme())
    }
    media.addEventListener('change', onSystemChange)
    window.addEventListener('storage', onStorage)
    onSystemChange()
    return () => {
      media.removeEventListener('change', onSystemChange)
      window.removeEventListener('storage', onStorage)
    }
  }, [])

  const theme = useMemo(
    () =>
      createTheme({
        palette: {
          mode,
          ...(mode === 'dark'
            ? {
                background: { default: '#181818', paper: '#262626' },
                text: { primary: '#f2f2f2', secondary: '#a3a3a3' },
                divider: '#383838',
                primary: { main: '#3b82f6', dark: '#2563eb' },
                action: { hover: '#303030' },
              }
            : {}),
        },
        typography: {
          body1: { fontSize: 13 },
          body2: { fontSize: 13 },
        },
        components: {
          MuiDialog: { styleOverrides: { paper: { borderRadius: 16 } } },
          MuiDialogTitle: {
            styleOverrides: { root: { fontSize: 16, fontWeight: 600, padding: '16px 20px' } },
          },
          MuiDialogContent: { styleOverrides: { root: { padding: '16px 20px' } } },
          MuiDialogActions: { styleOverrides: { root: { padding: '12px 20px 16px' } } },
          MuiTextField: { defaultProps: { size: 'small' } },
          MuiFormControl: { defaultProps: { size: 'small' } },
          MuiInputLabel: { styleOverrides: { sizeSmall: { fontSize: 14 } } },
          MuiOutlinedInput: {
            styleOverrides: {
              root: { borderRadius: 8 },
              // The outline measures the floating label in em units.
              notchedOutline: { fontSize: 14 },
              input: ({ ownerState }) =>
                ownerState.size === 'small' && !ownerState.multiline
                  ? { paddingBlock: 8, paddingLeft: ownerState.startAdornment ? 0 : 12 }
                  : {},
            },
          },
          MuiSelect: { styleOverrides: { icon: { fontSize: 20 } } },
          MuiAutocomplete: {
            defaultProps: { size: 'small' },
            styleOverrides: {
              root: {
                '& .MuiOutlinedInput-root.MuiInputBase-sizeSmall .MuiAutocomplete-input': {
                  paddingBlock: 2,
                  paddingLeft: 6,
                },
              },
              popupIndicator: { '& svg': { fontSize: 20 } },
              paper: { borderRadius: 8, fontSize: 13 },
              listbox: {
                paddingBlock: 4,
                '& .MuiAutocomplete-option': {
                  minHeight: 32,
                  padding: '6px 12px',
                  overflowWrap: 'anywhere',
                },
              },
            },
          },
          MuiMenu: {
            styleOverrides: { paper: { borderRadius: 8 }, list: { paddingBlock: 4 } },
          },
          MuiMenuItem: {
            defaultProps: { dense: true },
            styleOverrides: {
              root: {
                fontSize: 13,
                minHeight: 32,
                padding: '6px 12px',
                ...(mode === 'dark' && {
                  '&.Mui-selected': {
                    backgroundColor: 'var(--theme-blue-surface)',
                    color: 'var(--theme-blue-text)',
                    '&:hover, &.Mui-focusVisible': { backgroundColor: 'var(--theme-blue-hover)' },
                  },
                }),
              },
            },
          },
          MuiButton: {
            defaultProps: { size: 'small' },
            styleOverrides: {
              sizeSmall: { fontSize: 12, minHeight: 28, lineHeight: 1.5, borderRadius: 6 },
              root: ({ ownerState }) =>
                mode === 'dark' &&
                ownerState.color === 'primary' &&
                ownerState.variant !== 'contained'
                  ? {
                      color: 'var(--theme-blue-text)',
                      ...(ownerState.variant === 'outlined'
                        ? { borderColor: 'var(--theme-blue-border)' }
                        : {}),
                      '&:hover': { backgroundColor: 'var(--theme-blue-surface)' },
                    }
                  : {},
            },
          },
          MuiIconButton: {
            defaultProps: { size: 'small' },
            styleOverrides: {
              sizeSmall: { '--small-icon-size': '18px' },
            },
          },
          MuiSvgIcon: {
            // Keep the default on the icon so its own sx can override it.
            styleOverrides: {
              fontSizeSmall: { fontSize: 'var(--small-icon-size, 1.25rem)' },
            },
          },
          ...(mode === 'dark'
            ? {
                MuiPaper: { styleOverrides: { root: { backgroundImage: 'none' } } },
                MuiAlert: {
                  styleOverrides: {
                    standardInfo: {
                      backgroundColor: 'var(--theme-blue-surface)',
                      color: 'var(--theme-blue-text)',
                      '& .MuiAlert-icon': { color: 'inherit', opacity: 1 },
                    },
                  },
                },
              }
            : {}),
        },
      }),
    [mode]
  )
  const value = useMemo(
    () => ({
      preference,
      setPreference: (value) => {
        const next = normalizeTheme(value)
        updatePreference(next)
        try {
          localStorage.setItem(THEME_STORAGE_KEY, next)
          return true
        } catch {
          return false
        }
      },
    }),
    [preference]
  )

  return (
    <ThemeContext.Provider value={value}>
      <ThemeProvider theme={theme}>{children}</ThemeProvider>
    </ThemeContext.Provider>
  )
}
