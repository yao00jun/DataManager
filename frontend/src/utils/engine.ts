export type EngineTagType = 'default' | 'info' | 'success' | 'warning' | 'error' | 'primary'

export type EngineCategoryKey = 'all' | 'database' | 'web'

export type EngineFilterKey =
  | 'all'
  | 'mysql'
  | 'mariadb'
  | 'postgresql'
  | 'mongodb'
  | 'redis'
  | 'minio'
  | 'nginx'
  | 'apache'
  | 'tomcat'

export const ENGINE_CATEGORY_OPTIONS: ReadonlyArray<{ value: EngineCategoryKey; label: string }> = [
  { value: 'all', label: '全部类别' },
  { value: 'database', label: '数据库与存储' },
  { value: 'web', label: 'Web 服务器' },
]

export const ENGINE_FILTER_OPTIONS: ReadonlyArray<{
  value: EngineFilterKey
  label: string
  category?: Exclude<EngineCategoryKey, 'all'>
}> = [
  { value: 'all', label: '全部软件' },
  { value: 'mysql', label: 'MySQL', category: 'database' },
  { value: 'mariadb', label: 'MariaDB', category: 'database' },
  { value: 'postgresql', label: 'PostgreSQL', category: 'database' },
  { value: 'mongodb', label: 'MongoDB', category: 'database' },
  { value: 'redis', label: 'Redis', category: 'database' },
  { value: 'minio', label: 'MinIO', category: 'database' },
  { value: 'nginx', label: 'Nginx', category: 'web' },
  { value: 'apache', label: 'Apache', category: 'web' },
  { value: 'tomcat', label: 'Tomcat', category: 'web' },
]

export function isWebEngine(engine: string): boolean {
  return engine === 'nginx' || engine === 'apache' || engine === 'tomcat'
}

export function isDatabaseEngine(engine: string): boolean {
  return !isWebEngine(engine)
}

export function getEngineOptionsForCategory(category: EngineCategoryKey) {
  if (category === 'all') return ENGINE_FILTER_OPTIONS
  return ENGINE_FILTER_OPTIONS.filter((opt) => opt.value === 'all' || opt.category === category)
}

export function engineMeta(engine: string): {
  label: string
  short: string
  badgeColor: string
  badgeBg: string
  tagType: EngineTagType
} {
  switch (engine) {
    case 'mysql':
      return {
        label: 'MYSQL',
        short: 'MY',
        badgeColor: '#38bdf8',
        badgeBg: 'rgba(56, 189, 248, 0.16)',
        tagType: 'info',
      }
    case 'mariadb':
      return {
        label: 'MARIADB',
        short: 'MA',
        badgeColor: '#2dd4bf',
        badgeBg: 'rgba(45, 212, 191, 0.16)',
        tagType: 'primary',
      }
    case 'postgresql':
      return {
        label: 'POSTGRES',
        short: 'PG',
        badgeColor: '#60a5fa',
        badgeBg: 'rgba(96, 165, 250, 0.16)',
        tagType: 'success',
      }
    case 'mongodb':
      return {
        label: 'MONGODB',
        short: 'MG',
        badgeColor: '#4ade80',
        badgeBg: 'rgba(74, 222, 128, 0.16)',
        tagType: 'success',
      }
    case 'redis':
      return {
        label: 'REDIS',
        short: 'RD',
        badgeColor: '#f87171',
        badgeBg: 'rgba(248, 113, 113, 0.16)',
        tagType: 'error',
      }
    case 'minio':
      return {
        label: 'MINIO',
        short: 'MN',
        badgeColor: '#fbbf24',
        badgeBg: 'rgba(251, 191, 36, 0.16)',
        tagType: 'warning',
      }
    case 'nginx':
      return {
        label: 'NGINX',
        short: 'NG',
        badgeColor: '#34d399',
        badgeBg: 'rgba(52, 211, 153, 0.16)',
        tagType: 'success',
      }
    case 'apache':
      return {
        label: 'APACHE',
        short: 'AP',
        badgeColor: '#fb923c',
        badgeBg: 'rgba(251, 146, 60, 0.16)',
        tagType: 'warning',
      }
    case 'tomcat':
      return {
        label: 'TOMCAT',
        short: 'TC',
        badgeColor: '#fb7185',
        badgeBg: 'rgba(251, 113, 133, 0.16)',
        tagType: 'error',
      }
    default:
      return {
        label: engine.toUpperCase(),
        short: engine.slice(0, 2).toUpperCase(),
        badgeColor: '#94a3b8',
        badgeBg: 'rgba(148, 163, 184, 0.16)',
        tagType: 'default',
      }
  }
}

export function isSQLEngine(engine: string): boolean {
  return engine === 'mysql' || engine === 'mariadb' || engine === 'postgresql'
}

export function supportsBackup(engine: string): boolean {
  return (
    isSQLEngine(engine) ||
    engine === 'redis' ||
    engine === 'mongodb' ||
    engine === 'minio' ||
    isWebEngine(engine)
  )
}
