import { beforeEach, describe, expect, it, vi } from 'vitest'

import { api } from '../client'
import { createApiCases, type ApiCase, type ApiMethod, type MockedApiClient } from './fixtures'

vi.mock('../client', () => ({
  api: {
    get: vi.fn(),
    post: vi.fn(),
    put: vi.fn(),
    patch: vi.fn(),
  },
}))

const mockedApi = api as unknown as MockedApiClient
const methods: ApiMethod[] = ['get', 'post', 'put', 'patch']

beforeEach(() => {
  for (const method of methods) {
    mockedApi[method].mockReset()
  }
})

async function expectExactRequest(testCase: ApiCase) {
  mockedApi[testCase.method].mockResolvedValue({ data: testCase.responseData })

  const result = await testCase.call()
  testCase.assertResult(result)
  testCase.assertRequest(mockedApi)

  for (const method of methods) {
    if (method !== testCase.method) {
      expect(mockedApi[method]).not.toHaveBeenCalled()
    }
  }
}

describe('frontend API wrappers', () => {
  it.each(createApiCases())('$name', async (testCase) => {
    await expectExactRequest(testCase)
  })
})
