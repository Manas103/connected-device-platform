# Read model for the React console: every application, the scopes it currently
# holds an active token for, and the audit trail behind that grant. Nothing here
# is writable; the console displays authorization state, it does not grant it.
class ConsoleController < ApplicationController
  def applications
    apps = Application.includes(:access_tokens).all.map do |app|
      active_tokens = app.access_tokens.select(&:active?)
      {
        id: app.id,
        name: app.name,
        client_id: app.client_id,
        granted_scopes: active_tokens.flat_map(&:scope_list).uniq.sort,
        active_token_count: active_tokens.size
      }
    end
    render json: apps
  end

  def audit_trail
    app = Application.find(params[:application_id])
    entries = app.audit_logs.recent_first.limit(200).map do |log|
      {
        id: log.id,
        action: log.action,
        scope_used: log.scope_used,
        command: log.command,
        counter: log.counter,
        accepted: log.accepted,
        reason: log.reason,
        device: log.device&.external_id,
        created_at: log.created_at.iso8601
      }
    end
    render json: entries
  end
end
