require "rails_helper"

RSpec.describe "OAuth token issuance and scope enforcement", type: :request do
  # Named `client_app`, not `app`: RSpec request specs already define `#app` as
  # the Rack application under test, and a `let(:app)` here would silently
  # shadow it and break every request in the file.
  let!(:app_record) { Application.register!(name: "Third Party Fleet App") }
  let(:client_app) { app_record.first }
  let(:secret) { app_record.second }

  def token_for(scope)
    post "/oauth/token", params: { client_id: client_app.client_id, client_secret: secret, scope: scope }
    JSON.parse(response.body)["access_token"]
  end

  it "issues a token for a valid client credential pair" do
    post "/oauth/token", params: { client_id: client_app.client_id, client_secret: secret, scope: "device:read" }
    expect(response).to have_http_status(:created)
    body = JSON.parse(response.body)
    expect(body["scope"]).to eq("device:read")
  end

  it "rejects a wrong client secret" do
    post "/oauth/token", params: { client_id: client_app.client_id, client_secret: "wrong", scope: "device:read" }
    expect(response).to have_http_status(:unauthorized)
  end

  it "rejects a scope that is not on the known list" do
    post "/oauth/token", params: { client_id: client_app.client_id, client_secret: secret, scope: "root_access" }
    expect(response).to have_http_status(:bad_request)
  end

  it "records the issuance in the audit log" do
    expect { token_for("device:read") }.to change(AuditLog, :count).by(1)
    expect(AuditLog.last.action).to eq("token_issued")
  end

  describe "scope enforcement on the command endpoint" do
    let!(:device) { Device.create!(name: "Test Vehicle") }

    it "allows a command with device:command scope" do
      token = token_for("device:command")
      post "/devices/#{device.external_id}/commands", params: { command: "unlock" },
                                                        headers: { "Authorization" => "Bearer #{token}" }
      expect(response).to have_http_status(:created)
      body = JSON.parse(response.body)
      expect(body["counter"]).to eq(1)
      expect(body["signature"]).to be_present
    end

    it "forbids a command when the token only has device:read" do
      token = token_for("device:read")
      post "/devices/#{device.external_id}/commands", params: { command: "unlock" },
                                                        headers: { "Authorization" => "Bearer #{token}" }
      expect(response).to have_http_status(:forbidden)
    end

    it "rejects an unauthenticated request outright" do
      post "/devices/#{device.external_id}/commands", params: { command: "unlock" }
      expect(response).to have_http_status(:unauthorized)
    end

    it "records every command issuance in the audit trail exposed to the console" do
      token = token_for("device:command")
      post "/devices/#{device.external_id}/commands", params: { command: "unlock" },
                                                        headers: { "Authorization" => "Bearer #{token}" }
      get "/console/applications/#{client_app.id}/audit_trail"
      entries = JSON.parse(response.body)
      expect(entries.first["action"]).to eq("command_issued")
      expect(entries.first["command"]).to eq("unlock")
    end
  end
end
