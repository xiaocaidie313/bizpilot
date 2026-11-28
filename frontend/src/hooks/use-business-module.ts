import { matchPath, useLocation } from 'react-router'
import { navigation } from '@/config/navigation'

/** Derive business context from the same paths used to declare routes. */
export function useBusinessModule() {
  const { pathname } = useLocation()
  return navigation.find((module) => matchPath({ path: module.path, end: true }, pathname)) ?? null
}
