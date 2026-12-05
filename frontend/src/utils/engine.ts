export type EngineTagType = 'default' | 'info' | 'success' | 'warning' | 'error' | 'primary'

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
    default:
      return { label: engine.toUpperCase(), tagType: 'default' }
  }
}

export function isSQLEngine(engine: string): boolean {
  return engine === 'mysql' || engine === 'mariadb' || engine === 'postgresql'
}

export function supportsBackup(engine: string): boolean {
  return isSQLEngine(engine) || engine === 'redis'
}
