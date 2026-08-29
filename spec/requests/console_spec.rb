require "rails_helper"

RSpec.describe "Console read model", type: :request do
  it "reports only the scopes currently backed by an active token" do
    app, secret = Application.register!(name: "Console App")
    post "/oauth/token", params: { client_id: app.client_id, client_secret: secret, scope: "device:read" }
    token = JSON.parse(response.body)["access_token"]

    get "/console/applications"
    entry = JSON.parse(response.body).find { |a| a["id"] == app.id }
    expect(entry["granted_scopes"]).to eq(["device:read"])

    AccessToken.authenticate(token).revoke!
    get "/console/applications"
    entry = JSON.parse(response.body).find { |a| a["id"] == app.id }
    expect(entry["granted_scopes"]).to eq([])
  end
end
