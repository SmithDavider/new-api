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
import { useTranslation } from 'react-i18next'

import { SectionPageLayout } from '@/components/layout'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { ROLE } from '@/lib/roles'
import { useAuthStore } from '@/stores/auth-store'

import { RouteBindingsPanel } from './components/route-bindings'
import { RouteOverviewPanel } from './components/route-overview'
import { RouteProfilesPanel } from './components/route-profiles'
import { RouteStatusPanel } from './components/route-status'

export function Routing() {
  const { t } = useTranslation()
  const role = useAuthStore((state) => state.auth.user?.role ?? 0)
  const isAdmin = role >= ROLE.ADMIN

  return (
    <SectionPageLayout>
      <SectionPageLayout.Title>{t('Line Routing')}</SectionPageLayout.Title>
      <SectionPageLayout.Content>
        <Tabs defaultValue='overview' className='gap-4'>
          <TabsList>
            <TabsTrigger value='overview'>{t('Overview')}</TabsTrigger>
            {isAdmin ? (
              <>
                <TabsTrigger value='profiles'>
                  {t('Routing profiles')}
                </TabsTrigger>
                <TabsTrigger value='bindings'>
                  {t('Route bindings')}
                </TabsTrigger>
                <TabsTrigger value='status'>{t('Runtime status')}</TabsTrigger>
              </>
            ) : null}
          </TabsList>
          <TabsContent value='overview'>
            <RouteOverviewPanel />
          </TabsContent>
          {isAdmin ? (
            <>
              <TabsContent value='profiles'>
                <RouteProfilesPanel />
              </TabsContent>
              <TabsContent value='bindings'>
                <RouteBindingsPanel />
              </TabsContent>
              <TabsContent value='status'>
                <RouteStatusPanel />
              </TabsContent>
            </>
          ) : null}
        </Tabs>
      </SectionPageLayout.Content>
    </SectionPageLayout>
  )
}
