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
import { zodResolver } from '@hookform/resolvers/zod'
import { useTranslation } from 'react-i18next'
import { useForm } from 'react-hook-form'
import * as z from 'zod'

import {
  Form,
  FormControl,
  FormDescription,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from '@/components/ui/form'
import { Textarea } from '@/components/ui/textarea'

import { SettingsForm } from '../components/settings-form-layout'
import { SettingsPageFormActions } from '../components/settings-page-context'
import { SettingsSection } from '../components/settings-section'
import { useUpdateOption } from '../hooks/use-update-option'

const schema = z.object({
  SafetyPolicy: z.string().min(1, 'Policy is required'),
})

type Values = z.infer<typeof schema>

export function SafetyPolicySection({ defaultPolicy }: { defaultPolicy: string }) {
  const { t } = useTranslation()
  const updateOption = useUpdateOption()
  const form = useForm<Values>({
    resolver: zodResolver(schema),
    defaultValues: { SafetyPolicy: defaultPolicy },
  })

  const onSubmit = async (values: Values) => {
    try {
      JSON.parse(values.SafetyPolicy)
    } catch {
      form.setError('SafetyPolicy', { message: 'Invalid JSON' })
      return
    }
    await updateOption.mutateAsync({
      key: 'SafetyPolicy',
      value: values.SafetyPolicy,
    })
  }

  return (
    <SettingsSection title={t('Safety Policy')}>
      <Form {...form}>
        <SettingsForm onSubmit={form.handleSubmit(onSubmit)}>
          <SettingsPageFormActions
            onSave={form.handleSubmit(onSubmit)}
            onReset={() => form.reset()}
            isSaving={updateOption.isPending}
            isResetDisabled={!form.formState.isDirty}
          />
          <FormField
            control={form.control}
            name='SafetyPolicy'
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t('Policy JSON')}</FormLabel>
                <FormControl>
                  <Textarea className='font-mono text-xs' rows={24} {...field} />
                </FormControl>
                <FormDescription>
                  {t(
                    'Controls dangerous-command blocking, stream windows, audit retention, scoped rules, and optional moderation.'
                  )}
                </FormDescription>
                <FormMessage />
              </FormItem>
            )}
          />
        </SettingsForm>
      </Form>
    </SettingsSection>
  )
}
