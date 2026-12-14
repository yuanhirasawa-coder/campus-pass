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
import { Link } from '@tanstack/react-router'
import { useTranslation } from 'react-i18next'

import { Skeleton } from '@/components/ui/skeleton'
import { useSystemConfig } from '@/hooks/use-system-config'

type AuthLayoutProps = {
  children: React.ReactNode
}

export function AuthLayout({ children }: AuthLayoutProps) {
  const { t } = useTranslation()
  const { systemName, logo, loading } = useSystemConfig()

  return (
    <div className='relative grid h-svh max-w-none lg:grid-cols-[minmax(0,5fr)_minmax(0,7fr)]'>
      <aside
        aria-hidden='true'
        className='bg-sidebar text-sidebar-foreground relative hidden overflow-hidden lg:block'
      >
        <svg
          className='absolute inset-0 size-full'
          viewBox='0 0 500 800'
          preserveAspectRatio='xMidYMid slice'
        >
          <rect
            x='300'
            y='0'
            width='200'
            height='260'
            fill='var(--campus-lavender)'
          />
          <circle cx='400' cy='130' r='70' fill='var(--campus-peach)' />
          <circle cx='170' cy='430' r='150' fill='var(--primary)' />
          <rect
            x='170'
            y='430'
            width='330'
            height='140'
            fill='var(--campus-lavender)'
            opacity='0.35'
          />
        </svg>
        <div className='absolute right-10 bottom-10 left-10'>
          <p className='text-3xl leading-tight font-black break-words xl:text-4xl'>
            {systemName}
          </p>
        </div>
      </aside>
      <div className='relative grid'>
        <Link
          to='/'
          className='absolute top-4 left-4 z-10 flex items-center gap-2 transition-opacity hover:opacity-80 sm:top-8 sm:left-8'
        >
          <div className='relative h-8 w-8'>
            {loading ? (
              <Skeleton className='absolute inset-0 rounded-[22%]' />
            ) : (
              <img
                src={logo}
                alt={t('Logo')}
                className='h-8 w-8 rounded-[22%] object-cover'
              />
            )}
          </div>
          {loading ? (
            <Skeleton className='h-6 w-24' />
          ) : (
            <h1 className='text-xl font-medium'>{systemName}</h1>
          )}
        </Link>
        <div className='container flex items-center pt-16 sm:pt-0'>
          <div className='mx-auto flex w-full flex-col justify-center space-y-2 px-4 py-8 sm:w-[480px] sm:p-8'>
            {children}
          </div>
        </div>
      </div>
    </div>
  )
}
