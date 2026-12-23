import useSWR from 'swr'
import { createServiceClient } from '@/lib/client'
import { ShoppingListService } from '@/lib/gen/shoppinglist/v1/shoppinglist_pb'
import type {
  GetCustomListResponse,
  GetMealPlanExportItemsResponse,
  GetPlanIngredientGroupsResponse,
  ListStoresResponse,
  GetStoreCategoriesResponse
} from '@/lib/gen/shoppinglist/v1/shoppinglist_pb'
import { MealPlansService } from '@/lib/gen/mealplans/v1/mealplans_pb'
import { swrKeys } from '@/lib/swrKeys'

export function useCustomList() {
  const client = createServiceClient(ShoppingListService)
  return useSWR<GetCustomListResponse, Error>(swrKeys.shoppingList(''), () =>
    client.getCustomList({})
  )
}

export function useMealPlanExportItems(planId: string, excludedGroups: string[] = []) {
  const client = createServiceClient(ShoppingListService)
  const key = planId ? swrKeys.shoppingListExport(planId, excludedGroups) : null
  return useSWR<GetMealPlanExportItemsResponse, Error>(key, () =>
    client.getMealPlanExportItems({ planId, excludedGroups })
  )
}

export function usePlanIngredientGroups(planId: string) {
  const client = createServiceClient(ShoppingListService)
  return useSWR<GetPlanIngredientGroupsResponse, Error>(
    planId ? swrKeys.planIngredientGroups(planId) : null,
    () => client.getPlanIngredientGroups({ planId })
  )
}

export function useStores() {
  const client = createServiceClient(ShoppingListService)
  return useSWR<ListStoresResponse, Error>(swrKeys.stores, () => client.listStores({}))
}

export function useStoreCategories(storeId: string) {
  const client = createServiceClient(ShoppingListService)
  return useSWR<GetStoreCategoriesResponse, Error>(
    storeId ? swrKeys.storeCategories(storeId) : null,
    () => client.getStoreCategories({ storeId })
  )
}

interface AllExportItem {
  name: string
  amount: string
  unit: string
  recipeName: string
  groupName: string
}

interface AllIngredientGroup {
  recipeName: string
  groupName: string
}

type AllExportItems = { items: AllExportItem[] }

export function useAllMealPlanExportItems(excludedGroups: string[] = []) {
  const mealPlansClient = createServiceClient(MealPlansService)
  const shoppingClient = createServiceClient(ShoppingListService)
  const key = swrKeys.shoppingListExportAll(excludedGroups)
  return useSWR<AllExportItems, Error>(key, async () => {
    const plansResp = await mealPlansClient.listPlans({})
    const planIds = plansResp.plans.map((p) => p.id)
    if (planIds.length === 0) return { items: [] }
    const responses = await Promise.all(
      planIds.map((planId) => shoppingClient.getMealPlanExportItems({ planId, excludedGroups }))
    )
    return { items: responses.flatMap((r) => r.items as AllExportItem[]) }
  })
}

type AllIngredientGroups = { groups: AllIngredientGroup[] }

export function useAllPlanIngredientGroups() {
  const mealPlansClient = createServiceClient(MealPlansService)
  const shoppingClient = createServiceClient(ShoppingListService)
  return useSWR<AllIngredientGroups, Error>(swrKeys.planIngredientGroupsAll, async () => {
    const plansResp = await mealPlansClient.listPlans({})
    const planIds = plansResp.plans.map((p) => p.id)
    if (planIds.length === 0) return { groups: [] }
    const responses = await Promise.all(
      planIds.map((planId) => shoppingClient.getPlanIngredientGroups({ planId }))
    )
    const seen = new Set<string>()
    const groups: AllIngredientGroup[] = []
    for (const resp of responses) {
      for (const group of resp.groups) {
        if (!seen.has(group.groupName)) {
          seen.add(group.groupName)
          groups.push({ recipeName: group.recipeName, groupName: group.groupName })
        }
      }
    }
    return { groups }
  })
}
