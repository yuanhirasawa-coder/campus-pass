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
import { ArrowRight, Calculator, Clock, KeyRound, Ticket } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { GraduatedMeter } from '@/features/point-pools/components/graduated-meter'
import { useSystemConfig } from '@/hooks/use-system-config'
import { formatCurrencyFromUSD } from '@/lib/currency'
import { cn } from '@/lib/utils'

interface CampusPassHomeProps {
  isAuthenticated: boolean
}

export function CampusPassHome({ isAuthenticated }: CampusPassHomeProps) {
  const { t } = useTranslation()
  const { systemName } = useSystemConfig()
  const siteTitle = systemName || t('Campus AI Pass')

  const [students, setStudents] = useState(35)
  const [sessions, setSessions] = useState(4)
  const [usdPerStudentSession, setUsdPerStudentSession] = useState(0.5)

  const perSessionUsd =
    Math.max(0, students) * Math.max(0, usdPerStudentSession)
  const totalBudgetUsd = perSessionUsd * Math.max(0, sessions)

  const roleTiers = [
    { label: t('Student / Staff'), dot: 'bg-muted-foreground/60' },
    { label: t('Teacher / Manager'), dot: 'bg-primary' },
    { label: t('Super Manager'), dot: 'bg-success' },
  ]

  const pillars = [
    {
      icon: KeyRound,
      title: t('Cindy One-Click & Personal API Keys'),
      desc: t(
        'Students and teachers sign in to Cindy without copying secrets, while still able to generate OpenAI-compatible personal API keys for IDEs and scripts.'
      ),
    },
    {
      icon: Ticket,
      title: t('Three-Tier Roles & Point Pools'),
      desc: t(
        'Admins oversee campus quota and teacher permissions; teachers fund and share class point pools via link; students claim and focus on learning.'
      ),
    },
    {
      icon: Clock,
      title: t('Open Claim Windows & Auto Refund'),
      desc: t(
        'Limit claiming to class hours, pause or close a session anytime, and automatically return unclaimed teacher pool budget back to the teacher.'
      ),
    },
  ]

  const steps = [
    {
      num: '1',
      title: t('Sign In to Your Campus Account'),
      desc: t(
        'Register or sign in with your account. New accounts start as Student/User; admins can promote faculty to Teacher.'
      ),
    },
    {
      num: '2',
      title: t('Create a Class Point Pool'),
      desc: t(
        'Teachers set total USD budget, per-student quota, and optional class claim hours to get a shareable link.'
      ),
    },
    {
      num: '3',
      title: t('Claim & Connect in Seconds'),
      desc: t(
        'Students open the link to receive quota immediately, then connect via Cindy one-click login or their own API key.'
      ),
    },
    {
      num: '4',
      title: t('Close & Reclaim Unused Budget'),
      desc: t(
        'Close the pool after class to prevent further claims and return any unspent teacher balance automatically.'
      ),
    },
  ]

  return (
    <div className='cp-landing bg-background text-foreground'>
      <div className='cp-landing__glow' aria-hidden='true' />

      {/* Hero */}
      <section className='border-border border-b px-6 pt-20 pb-16 md:pt-28 md:pb-24'>
        <div className='mx-auto grid max-w-6xl items-center gap-12 lg:grid-cols-[minmax(0,1fr)_400px]'>
          <div className='space-y-6'>
            <h1 className='text-4xl leading-[1.1] font-bold tracking-[-0.03em] text-balance sm:text-5xl'>
              {siteTitle}
              <span className='text-primary mt-2.5 block text-2xl font-semibold tracking-[-0.02em] sm:text-3xl'>
                {t('Structured AI Quota Sharing for Classes & Workshops')}
              </span>
            </h1>

            <p className='text-muted-foreground max-w-xl text-base leading-relaxed'>
              {t(
                'Distribute AI model quota clearly across administrators, teachers, and students. Support one-click Cindy desktop authorization alongside standard OpenAI-compatible API keys.'
              )}
            </p>

            <div className='flex flex-wrap items-center gap-3 pt-1'>
              {isAuthenticated ? (
                <Button size='lg' render={<Link to='/dashboard' />}>
                  {t('Go to Overview')}
                  <ArrowRight className='ml-1.5 size-4' />
                </Button>
              ) : (
                <Button size='lg' render={<Link to='/sign-in' />}>
                  {t('Sign In')}
                  <ArrowRight className='ml-1.5 size-4' />
                </Button>
              )}
              <Button
                variant='outline'
                size='lg'
                render={<a href='#intro-budget' />}
              >
                <Calculator className='size-4' data-icon='inline-start' />
                {t('Estimate Course Budget')}
              </Button>
            </div>

            <div className='flex flex-wrap items-center gap-x-5 gap-y-2 pt-3'>
              {roleTiers.map((tier) => (
                <span
                  key={tier.label}
                  className='text-muted-foreground inline-flex items-center gap-2 text-xs font-medium'
                >
                  <span className={cn('size-1.5 rounded-full', tier.dot)} />
                  {tier.label}
                </span>
              ))}
            </div>
          </div>

          {/* Ticket-style Pass Preview (zero nested cards; crisp hairline splits) */}
          <div className='cp-pass cp-animate-rise bg-card relative overflow-hidden rounded-xl border'>
            <div className='space-y-4 p-6'>
              <div className='flex items-center justify-between gap-2'>
                <div className='text-base font-bold'>
                  {t('AI Prompt & Coding Workshop')}
                </div>
                <span className='bg-[var(--campus-ok-soft)] text-success shrink-0 rounded-full px-2.5 py-0.5 text-xs font-medium'>
                  {t('Open Now')}
                </span>
              </div>
              <div className='text-muted-foreground text-xs'>
                {t('Mon / Wed 09:00–12:00 · Cindy + Personal API Key')}
              </div>

              <div className='space-y-1.5 pt-1'>
                <GraduatedMeter
                  percent={62}
                  tone='primary'
                  aria-label={t('Sample Class Pass')}
                />
                <div className='text-muted-foreground flex items-center justify-between text-xs tabular-nums'>
                  <span>
                    {t('Per Student')}: <strong className='text-foreground'>$1.00</strong>
                  </span>
                  <span>
                    {t('Class Budget')}: <strong className='text-foreground'>$40.00</strong>
                  </span>
                </div>
              </div>
            </div>

            <div className='border-t border-dashed border-[var(--campus-border-dashed)] bg-[var(--campus-stub-bg)] px-6 py-4 text-xs'>
              <div className='text-muted-foreground flex items-center justify-between'>
                <span>{t('Claim Code')}</span>
                <code className='text-foreground font-mono font-semibold'>
                  k7m9p2
                </code>
              </div>
            </div>
          </div>
        </div>
      </section>

      {/* Three Pillars (single hairline-divided table band) */}
      <section className='px-6 py-16 md:py-20'>
        <div className='mx-auto max-w-6xl space-y-8'>
          <h2 className='text-2xl font-bold tracking-[-0.025em] sm:text-3xl'>
            {t('Built for real classroom workflows')}
          </h2>

          <div className='cp-surface bg-card divide-border grid overflow-hidden rounded-xl border md:grid-cols-3 md:divide-x'>
            {pillars.map((pillar, idx) => {
              const Icon = pillar.icon
              return (
                <div
                  key={pillar.title}
                  className={cn(
                    idx > 0 && 'border-border border-t md:border-t-0',
                    'cp-cell flex flex-col gap-3.5 p-6'
                  )}
                >
                  <span className='cp-chip'>
                    <Icon className='size-5' />
                  </span>
                  <h3 className='text-base font-semibold'>{pillar.title}</h3>
                  <p className='text-muted-foreground text-sm leading-relaxed'>
                    {pillar.desc}
                  </p>
                </div>
              )
            })}
          </div>
        </div>
      </section>

      {/* Four Steps */}
      <section className='border-border bg-card/40 border-y px-6 py-16 md:py-20'>
        <div className='mx-auto max-w-6xl space-y-8'>
          <h2 className='text-2xl font-bold tracking-[-0.025em] sm:text-3xl'>
            {t('From setup to class session in four steps')}
          </h2>

          <div className='cp-surface bg-card divide-border grid overflow-hidden rounded-xl border sm:grid-cols-2 lg:grid-cols-4 lg:divide-x'>
            {steps.map((step, idx) => (
              <div
                key={step.num}
                className={cn(
                  idx > 0 && 'border-border border-t lg:border-t-0',
                  'cp-cell space-y-2.5 p-5'
                )}
              >
                <span className='bg-secondary text-primary inline-flex size-6 items-center justify-center rounded-full text-xs font-bold tabular-nums'>
                  {step.num}
                </span>
                <h3 className='text-sm font-semibold'>{step.title}</h3>
                <p className='text-muted-foreground text-xs leading-relaxed'>
                  {step.desc}
                </p>
              </div>
            ))}
          </div>
        </div>
      </section>

      {/* Interactive Course Budget Estimator (#intro-budget) */}
      <section id='intro-budget' className='scroll-mt-20 px-6 py-16 md:py-24'>
        <div className='mx-auto max-w-6xl'>
          <div className='cp-surface bg-card grid overflow-hidden rounded-xl border lg:grid-cols-[minmax(0,1fr)_340px]'>
            <div className='space-y-6 p-6 sm:p-8'>
              <div className='space-y-1.5'>
                <h2 className='text-2xl font-bold tracking-[-0.025em]'>
                  {t('Course Budget Estimator')}
                </h2>
                <p className='text-muted-foreground max-w-xl text-sm'>
                  {t(
                    'Estimate how much USD quota to allocate for a workshop or semester course before creating your point pool.'
                  )}
                </p>
              </div>

              <div className='grid gap-4 sm:grid-cols-3'>
                <div className='space-y-2'>
                  <Label htmlFor='est-students'>{t('Students')}</Label>
                  <Input
                    id='est-students'
                    type='number'
                    min={1}
                    max={2000}
                    value={students}
                    onChange={(e) => setStudents(Number(e.target.value) || 0)}
                    className='tabular-nums'
                  />
                </div>
                <div className='space-y-2'>
                  <Label htmlFor='est-sessions'>{t('Class Sessions')}</Label>
                  <Input
                    id='est-sessions'
                    type='number'
                    min={1}
                    max={100}
                    value={sessions}
                    onChange={(e) => setSessions(Number(e.target.value) || 0)}
                    className='tabular-nums'
                  />
                </div>
                <div className='space-y-2'>
                  <Label htmlFor='est-per-usd'>
                    {t('USD / Student / Session')}
                  </Label>
                  <Input
                    id='est-per-usd'
                    type='number'
                    min={0.05}
                    step={0.1}
                    max={100}
                    value={usdPerStudentSession}
                    onChange={(e) =>
                      setUsdPerStudentSession(Number(e.target.value) || 0)
                    }
                    className='tabular-nums'
                  />
                </div>
              </div>
            </div>

            <div className='flex flex-col justify-between gap-5 border-t border-dashed border-[var(--campus-border-dashed)] bg-[var(--campus-stub-bg)] p-6 sm:p-8 lg:border-t-0 lg:border-l'>
              <div className='space-y-4 tabular-nums'>
                <div>
                  <div className='text-muted-foreground text-xs'>
                    {t('Per Session Pool')}
                  </div>
                  <div className='mt-0.5 text-xl font-bold'>
                    {formatCurrencyFromUSD(perSessionUsd)}
                  </div>
                </div>
                <div>
                  <div className='text-muted-foreground text-xs'>
                    {t('Estimated Total Course Budget')}
                  </div>
                  <div className='text-primary mt-0.5 text-3xl font-bold'>
                    {formatCurrencyFromUSD(totalBudgetUsd)}
                  </div>
                </div>
              </div>

              <div className='space-y-3'>
                <p className='text-muted-foreground text-xs leading-relaxed'>
                  {t(
                    'Illustrative planning estimate only. Actual cost depends on model selection and prompt length.'
                  )}
                </p>
                <Button
                  className='w-full'
                  render={
                    <Link to={isAuthenticated ? '/dashboard' : '/sign-in'} />
                  }
                >
                  {isAuthenticated
                    ? t('Open Dashboard')
                    : t('Sign In to Start')}
                </Button>
              </div>
            </div>
          </div>
        </div>
      </section>
    </div>
  )
}
