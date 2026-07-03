import type { Mock } from 'vitest'

export type ApiMethod = 'get' | 'post' | 'put' | 'patch'

export interface MockedApiClient {
  get: Mock
  post: Mock
  put: Mock
  patch: Mock
}

export interface ApiCase {
  name: string
  method: ApiMethod
  call: () => Promise<unknown>
  responseData: unknown
  assertRequest: (client: MockedApiClient) => void
  assertResult: (result: unknown) => void
}
