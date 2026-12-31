export const compactFieldSx = {
  '& .MuiOutlinedInput-root': { fontSize: 13, borderRadius: 2 },
  '& .MuiOutlinedInput-input:not(.MuiAutocomplete-input)': { py: 1, pl: 1.5 },
  '& .MuiInputLabel-root': { fontSize: 14 },
  '& .MuiSelect-icon': { fontSize: 20 },
}

export const compactMenuSlots = {
  paper: { sx: { borderRadius: 2 } },
  list: {
    dense: true,
    sx: { py: 0.5, '& .MuiMenuItem-root': { fontSize: 13, px: 1.5 } },
  },
}
