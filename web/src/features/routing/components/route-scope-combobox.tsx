/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import { Check, ChevronsUpDown } from 'lucide-react'
import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import {
  Command,
  CommandEmpty,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
} from '@/components/ui/command'
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from '@/components/ui/popover'
import { cn } from '@/lib/utils'

import { getRouteScopeOptions } from '../api'
import type { RouteScopeOption, RouteScopeType } from '../types'

type RouteScopeComboboxProps = {
  id?: string
  scopeType: RouteScopeType
  value: string
  selectedLabel?: string
  selectedDescription?: string
  disabled?: boolean
  onChange: (option: RouteScopeOption) => void
}

export function RouteScopeCombobox({
  id,
  scopeType,
  value,
  selectedLabel,
  selectedDescription,
  disabled,
  onChange,
}: RouteScopeComboboxProps) {
  const { t } = useTranslation()
  const [open, setOpen] = useState(false)
  const [keyword, setKeyword] = useState('')
  const [options, setOptions] = useState<RouteScopeOption[]>([])
  const [loading, setLoading] = useState(false)

  useEffect(() => {
    let alive = true
    setLoading(true)
    const timer = window.setTimeout(
      async () => {
        const response = await getRouteScopeOptions(scopeType, keyword.trim())
        if (!alive) return
        setOptions(response.success ? response.data || [] : [])
        setLoading(false)
      },
      keyword.trim() ? 250 : 0
    )
    return () => {
      alive = false
      window.clearTimeout(timer)
    }
  }, [keyword, scopeType])

  const selectedOption = options.find((option) => option.value === value)
  const label = selectedLabel || selectedOption?.label || ''
  const description = selectedDescription || selectedOption?.description || ''

  return (
    <Popover
      open={open}
      onOpenChange={(nextOpen) => {
        setOpen(nextOpen)
        if (!nextOpen) setKeyword('')
      }}
    >
      <PopoverTrigger
        render={
          <Button
            id={id}
            type='button'
            variant='outline'
            role='combobox'
            aria-expanded={open}
            disabled={disabled}
            className='border-input h-auto min-h-10 w-full justify-between gap-2 px-3 py-2 text-start font-normal shadow-none'
          />
        }
      >
        <span className='min-w-0 flex-1'>
          <span
            className={cn('block truncate', !label && 'text-muted-foreground')}
          >
            {label || t('Select…')}
          </span>
          {description ? (
            <span className='text-muted-foreground block truncate text-xs'>
              {description}
            </span>
          ) : null}
        </span>
        <ChevronsUpDown className='size-4 shrink-0 opacity-50' />
      </PopoverTrigger>
      <PopoverContent
        className='w-[var(--anchor-width)] overflow-hidden rounded-xl p-0 shadow-lg'
        align='start'
      >
        <Command shouldFilter={false}>
          <CommandInput
            placeholder={t('Search...')}
            value={keyword}
            onValueChange={setKeyword}
          />
          <CommandList className='max-h-[320px]'>
            <CommandEmpty>
              {loading ? t('Loading...') : t('No results found.')}
            </CommandEmpty>
            <CommandGroup>
              {options.map((option) => (
                <CommandItem
                  key={option.value}
                  value={option.value}
                  onSelect={() => {
                    onChange(option)
                    setOpen(false)
                    setKeyword('')
                  }}
                  className='items-start gap-2 rounded-lg px-3 py-2'
                >
                  <Check
                    aria-hidden='true'
                    className={cn(
                      'mt-0.5 size-4 shrink-0',
                      value === option.value ? 'opacity-100' : 'opacity-0'
                    )}
                  />
                  <span className='min-w-0 flex-1'>
                    <span className='block truncate font-medium'>
                      {option.label}
                    </span>
                    {option.description ? (
                      <span className='text-muted-foreground block truncate text-xs'>
                        {option.description}
                      </span>
                    ) : null}
                  </span>
                </CommandItem>
              ))}
            </CommandGroup>
          </CommandList>
        </Command>
      </PopoverContent>
    </Popover>
  )
}
