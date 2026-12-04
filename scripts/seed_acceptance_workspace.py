# Seeds a user, an owner membership in a fresh workspace and an unscoped PAT; prints the token.
# Run inside the sbomify backend: python manage.py shell < seed_acceptance_workspace.py
from sbomify.apps.access_tokens.models import AccessToken
from sbomify.apps.access_tokens.utils import create_personal_access_token, hash_token
from sbomify.apps.core.models import User
from sbomify.apps.core.utils import number_to_random_token
from sbomify.apps.teams.models import Member, Workspace

user, _ = User.objects.get_or_create(username="tf-acc", defaults={"email": "tf-acc@example.com"})
workspace = Workspace.objects.create(name="tf-acc workspace")
workspace.key = number_to_random_token(workspace.pk)
workspace.save()
Member.objects.create(user=user, team=workspace, role="owner", is_default_team=True)
token = create_personal_access_token(user)
AccessToken.objects.create(token_hash=hash_token(token), user=user, team=workspace, description="tf-acc")
print("SBOMIFY_TOKEN=" + token)
