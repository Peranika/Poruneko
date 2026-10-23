import { t } from '../i18n'

/**
 * The user's own rating of a work in stars (★☆☆☆☆ to ★★★★★). With onChange the stars can be pressed; pressing the
 * star it has now clears it
 */
export function StarRating({ value, onChange }: { value: number; onChange?: (rating: number) => void }) {
  const stars = [1, 2, 3, 4, 5]
  if (!onChange) {
    return (
      <span className="stars" title={t('rating.stars', { n: value })}>
        {stars.map((n) => (n <= value ? '★' : '☆')).join('')}
      </span>
    )
  }
  return (
    <span className="stars stars-edit">
      {stars.map((n) => (
        <button
          key={n}
          type="button"
          className={n <= value ? 'on' : ''}
          title={n === value ? t('rating.clear') : t('rating.stars', { n })}
          onClick={(e) => {
            e.stopPropagation()
            onChange(n === value ? 0 : n)
          }}
        >
          {n <= value ? '★' : '☆'}
        </button>
      ))}
    </span>
  )
}
