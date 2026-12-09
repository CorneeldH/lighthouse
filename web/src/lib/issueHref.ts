import { getGetLatestCommentUrl } from '@/api/lighthouse'

// issueHref is the link of an issue in a view: the serve endpoint that redirects to its newest
// comment, like IssueLink. An empty url marks an issue outside the served repos, which the
// endpoint does not know; it gets no link.
export function issueHref(repo: string, issue: number, url: string): string | undefined {
  return url === '' ? undefined : getGetLatestCommentUrl({ repo, issue })
}
