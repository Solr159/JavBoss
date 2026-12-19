import { useState } from 'react'
import AddRoundedIcon from '@mui/icons-material/AddRounded'
import { Button } from '@mui/material'
import { getErrorMessage } from '@/utils/errors'
import { zh } from '@/utils/i18n'

export default function TagCreateForm({
  tags,
  onCreateTag,
  onToggleChoice,
  onCreatingChange,
  disabled,
}) {
  const [value, setValue] = useState('')
  const [error, setError] = useState('')
  const name = value.trim()
  const existing = name && tags.find((tag) => tag.name === name)

  const submit = async (event) => {
    event.preventDefault()
    if (!name || disabled) return
    setError('')
    onCreatingChange(true)
    try {
      const tag = existing || (await onCreateTag(name))
      if (!tag?.id) throw new Error(zh('新建标签失败', 'Failed to create tag'))
      onToggleChoice(tag.id, true)
      setValue('')
    } catch (err) {
      setError(getErrorMessage(err))
    } finally {
      onCreatingChange(false)
    }
  }

  return (
    <form onSubmit={submit} className="mb-3 space-y-2">
      <div className="flex gap-2">
        <input
          value={value}
          onChange={(event) => {
            setValue(event.target.value)
            setError('')
          }}
          aria-label={zh('新建标签', 'New tag')}
          placeholder={zh('新建标签', 'New tag')}
          className="form-field min-w-0 flex-1 rounded border border-gray-200 px-3 py-2 text-sm outline-none focus:border-blue-500 focus:ring-2 focus:ring-blue-100"
          disabled={disabled}
        />
        <Button
          type="submit"
          variant="outlined"
          size="small"
          startIcon={<AddRoundedIcon fontSize="small" />}
          disabled={!name || disabled}
        >
          {existing ? zh('选中', 'Select') : zh('新建', 'Create')}
        </Button>
      </div>
      {error && (
        <div role="alert" className="text-sm text-red-600 dark:text-red-300">
          {error}
        </div>
      )}
    </form>
  )
}
