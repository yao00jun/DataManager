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

export function engineMeta(engine: string): { label: string; tagType: EngineTagType } {
  switch (engine) {
    case 'mysql':
      return { label: 'MYSQL', tagType: 'info' }
    case 'mariadb':
      return { label: 'MARIADB', tagType: 'primary' }
    case 'postgresql':
      return { label: 'POSTGRES', tagType: 'success' }
    case 'mongodb':
      return { label: 'MONGODB', tagType: 'success' }
    case 'redis':
      return { label: 'REDIS', tagType: 'error' }
    case 'minio':
      return { label: 'MINIO', tagType: 'warning' }
    case 'nginx':
      return { label: 'NGINX', tagType: 'success' }
    case 'apache':
      return { label: 'APACHE', tagType: 'warning' }
    case 'tomcat':
      return { label: 'TOMCAT', tagType: 'error' }
    default:
      return { label: engine.toUpperCase(), tagType: 'default' }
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
